package main

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"time"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

var ownerHashPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

type ownerCommandRequest struct {
	CommandID  string `json:"command_id"`
	DeviceID   string `json:"device_id"`
	WireSHA256 string `json:"wire_sha256"`
	ClaimToken string `json:"claim_token,omitempty"`
	Result     string `json:"result,omitempty"`
}
type ownerCommandResponse struct {
	State      string `json:"state"`
	ClaimToken string `json:"claim_token,omitempty"`
	ExpiresAt  int64  `json:"expires_at,omitempty"`
}
type ownerCommandClient struct{ platform *sdk.PlatformClient }

func (o *ownerCommandClient) claim(ctx context.Context, r ownerCommandRequest) (ownerCommandResponse, error) {
	return o.call(ctx, "/api/v1/plugin/commands/claim", r)
}
func (o *ownerCommandClient) complete(ctx context.Context, r ownerCommandRequest) (ownerCommandResponse, error) {
	return o.call(ctx, "/api/v1/plugin/commands/complete", r)
}
func (o *ownerCommandClient) call(ctx context.Context, path string, r ownerCommandRequest) (ownerCommandResponse, error) {
	var out ownerCommandResponse
	if o == nil || o.platform == nil {
		return out, errors.New("owner command authority unavailable")
	}
	raw, e := o.platform.Post(ctx, path, r)
	if e != nil {
		return out, e
	}
	if json.Unmarshal(raw, &out) != nil || out.State == "" {
		return ownerCommandResponse{}, errors.New("invalid owner response")
	}
	return out, nil
}

// On ambiguous errors the execution claim, not this process, owns replay.
// No retry of a physical write or claim token recovery. A prior completed claim
// may replay only its exact result ACK, never a physical action.
func (h *handler) ownerExecute(ctx context.Context, id string, gen uint64, cmdID, digest string, cmd map[string]any) (int, bool) {
	r := ownerCommandRequest{CommandID: cmdID, DeviceID: id, WireSHA256: digest}
	claim, e := h.commandOwner.claim(ctx, r)
	if e != nil {
		return 1, false
	}
	switch claim.State {
	case "verified":
		if claim.ClaimToken == "" {
			return 0, true
		}
	case "failed", "uncertain":
		if claim.ClaimToken == "" {
			return 1, true
		}
	case "claimed":
		return 1, false
	case "execute":
		if !ownerHashPattern.MatchString(claim.ClaimToken) {
			return 1, false
		}
		deadline := time.UnixMilli(claim.ExpiresAt)
		if !deadline.After(time.Now()) || deadline.After(time.Now().Add(24*time.Hour)) {
			return 1, false
		}
		run, cancel := context.WithDeadline(ctx, deadline)
		res, _ := h.executeCommand(run, sdk.CommandRequest{DeviceID: id, Command: cmd}, gen)
		cancel()
		// Failure includes ambiguous transport/late readback and is conservatively
		// recorded as uncertain; never falsely assert no side effect.
		r.Result = "uncertain"
		result := 1
		if res.OK {
			r.Result = "verified"
			result = 0
		}
		r.ClaimToken = claim.ClaimToken
		done, e := h.commandOwner.complete(ctx, r)
		if e == nil && done.State == r.Result && done.ClaimToken == "" {
			return result, true
		}
	}
	return 1, false
}
