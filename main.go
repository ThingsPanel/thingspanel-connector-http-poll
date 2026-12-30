package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

func main() {
	info := sdk.FromEnv()
	if info.ServiceIdentifier == "" || info.InstanceID == "" {
		slog.Error("CONNECTOR_SERVICE_IDENTIFIER and CONNECTOR_INSTANCE_ID are required")
		os.Exit(1)
	}
	allowed, err := parseAllowCIDRs(os.Getenv("HTTP_POLL_ALLOWED_CIDRS"))
	if err != nil || (info.BackendURL != "" && len(allowed) == 0) {
		slog.Error("HTTP_POLL_ALLOWED_CIDRS is required for managed mode and must contain explicit valid device/API network CIDRs")
		os.Exit(1)
	}
	if len(allowed) == 0 {
		allowed, _ = parseAllowCIDRs("127.0.0.0/8,::1/128")
	}
	h := newHandler(info)
	h.allowedCIDRs = allowed
	localTrust, err := loadLocalTLS(os.Getenv("HTTP_POLL_LOCAL_TLS_ENDPOINT"), os.Getenv("HTTP_POLL_LOCAL_TLS_CERT_B64"), allowed)
	if err != nil {
		slog.Error("invalid operator TLS configuration", "error", err)
		os.Exit(1)
	}
	h.localTrust = localTrust
	// SDK HTTP candidate is intentionally gated off in managed environments.
	h.enableControl = info.BackendURL == "" && os.Getenv("HTTP_POLL_ALLOW_CONTROL_TEST") == "true"
	server := sdk.NewServer(info, h)
 if info.BackendURL!="" && info.RuntimeToken!="" && os.Getenv("HTTP_POLL_MANAGED_CONTROL_TEST")=="true" {
 h.commandOwner=&ownerCommandClient{platform:server.Platform()}
 h.managedControl=true
 h.freshRoute=func(ctx context.Context,id,number,token string,cfg map[string]any)bool{return freshPlatformRoute(ctx,server.Platform(),id,number,token,cfg)}
 // Older servers lacking the owner API reject each command before any write;
 // telemetry and plugin health remain available.
 }

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go h.runTelemetry(ctx)
	go startReconciliation(ctx, server.Platform(), h)
	if err := server.Run(ctx); err != nil {
		slog.Error("connector stopped", "error", err)
		os.Exit(1)
	}
}
