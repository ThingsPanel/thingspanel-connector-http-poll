package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	mqtt "github.com/eclipse/paho.mqtt.golang"
	sdk "github.com/thingspanel/device-connector-sdk-go"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

var commandIDPattern = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)
var deviceNumberPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,200}$`)

type commandRecord struct {
	Digest   string
	At       int64
	Result   int
	Complete bool
}
type commandJournal struct {
	mu      sync.Mutex
	path    string
	records map[string]commandRecord
}

func openCommandJournal(path string) (*commandJournal, error) {
	if path == "" || !filepath.IsAbs(path) {
		return nil, errors.New("explicit absolute journal path required")
	}
	if s, e := os.Stat(filepath.Dir(path)); e != nil || !s.IsDir() || s.Mode().Perm()&0077 != 0 {
		return nil, errors.New("journal directory must be private 0700")
	}
	j := &commandJournal{path: path, records: map[string]commandRecord{}}
	if s, e := os.Lstat(path); e == nil {
		if !s.Mode().IsRegular() || s.Mode().Perm()&0077 != 0 || s.Size() > 4<<20 {
			return nil, errors.New("invalid command journal file")
		}
		raw, e := os.ReadFile(path)
		if e != nil || json.Unmarshal(raw, &j.records) != nil || j.records == nil {
			return nil, errors.New("invalid command journal data")
		}
	} else if !os.IsNotExist(e) {
		return nil, e
	}
	if len(j.records) > 4096 {
		return nil, errors.New("command journal over capacity")
	}
	// Probe actual writable durable storage at startup. No control readiness from a readable-only path.
 if err:=j.persistLocked();err!=nil{return nil,err}
 return j, nil
}
func (j *commandJournal) persistLocked() error {
	raw, e := json.Marshal(j.records)
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(j.path), ".command-journal-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(raw); e != nil {
		f.Close()
		return e
	}
	if e = f.Sync(); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	if e = os.Rename(f.Name(), j.path); e != nil {
		return e
	}
	dir, e := os.Open(filepath.Dir(j.path))
	if e != nil {
		return e
	}
	defer dir.Close()
	return dir.Sync()
}
func (j *commandJournal) begin(key, digest string, dup bool) (commandRecord, bool, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if r, ok := j.records[key]; ok {
		if r.Digest != digest {
			return r, false, errors.New("command identifier conflicts")
		}
		return r, false, nil
	}
	// Broker TTL maximum 24h; retain for at least 48h. No delayed local queue.
	if dup {
		return commandRecord{}, false, errors.New("unseen duplicate cannot establish fresh command")
	}
	now := time.Now().Unix()
	for k, r := range j.records {
		if now-r.At > 48*3600 {
			delete(j.records, k)
		}
	}
	if len(j.records) >= 4096 {
		return commandRecord{}, false, errors.New("command journal full")
	}
	r := commandRecord{Digest: digest, At: now, Result: 1}
	j.records[key] = r
	if e := j.persistLocked(); e != nil {
		return r, false, e
	}
	return r, true, nil
}
func (j *commandJournal) finish(key string, result int) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	r, ok := j.records[key]
	if !ok {
		return errors.New("missing command record")
	}
	r.Complete = true
	r.Result = result
	old := j.records[key]
	j.records[key] = r
	if e := j.persistLocked(); e != nil {
		j.records[key] = old
		return e
	}
	return nil
}

// Exact wire payload. No private CommandFrame: broker explicitly unwraps it.
func parseWireCommand(body []byte) (map[string]any, error) {
	if len(body) == 0 || len(body) > 4096 {
		return nil, errors.New("invalid command size")
	}
	d := json.NewDecoder(bytes.NewReader(body))
	// A strict object reader also rejects duplicate keys before decoding params.
	obj := map[string]any{}
	if e := decodeUniqueObject(d, obj); e != nil {
		return nil, e
	}
	if d.Decode(new(any)) != io.EOF {
		return nil, errors.New("trailing command bytes")
	}
	if len(obj) != 2 {
		return nil, errors.New("invalid command shape")
	}
	if _, ok := obj["method"].(string); !ok {
		return nil, errors.New("invalid method")
	}
	if _, ok := obj["params"].(map[string]any); !ok {
		return nil, errors.New("invalid params")
	}
	return obj, nil
}
func decodeUniqueObject(d *json.Decoder, obj map[string]any) error {
	t, e := d.Token()
	if e != nil || t != json.Delim('{') {
		return errors.New("expected command object")
	}
	for d.More() {
		k, e := d.Token()
		if e != nil {
			return e
		}
		name, ok := k.(string)
		if !ok {
			return errors.New("invalid key")
		}
		if _, ok := obj[name]; ok {
			return errors.New("duplicate key")
		}
		if name == "params" {
			p := map[string]any{}
			if e := decodeUniqueObject(d, p); e != nil {
				return e
			}
			obj[name] = p
		} else {
			var x any
			if e := d.Decode(&x); e != nil {
				return e
			}
			switch x.(type) {
			case map[string]any, []any:
				return errors.New("unexpected nested argument")
			}
			obj[name] = x
		}
	}
	t, e = d.Token()
	if e != nil || t != json.Delim('}') {
		return errors.New("invalid end")
	}
	return nil
}
func (h *handler) receiveCommand(client mqtt.Client, id string, gen uint64, topic string, body []byte, retained, dup bool) {
	if retained || !h.managedControl || (h.commandJournal == nil && h.commandOwner==nil) || h.freshRoute == nil {
		return
	}
	h.mu.Lock()
	b := h.bound[id]
	if b == nil || b.generation != gen || b.client != client || b.config.ControlProfile == "" {
		h.mu.Unlock()
		return
	}
	number, token, cfg := b.platformNumber, b.token, clone(b.raw)
	h.mu.Unlock()
	if !deviceNumberPattern.MatchString(number) {
		return
	}
	prefix := "plugin/http-poll/devices/command/" + number + "/"
	if !strings.HasPrefix(topic, prefix) {
		return
	}
	cmdID := strings.TrimPrefix(topic, prefix)
	if !commandIDPattern.MatchString(cmdID) {
		return
	}
	cmd, err := parseWireCommand(body)
	if err != nil {
		return
	}
	// Fresh authenticated management read for every new delivery, not stale binding cache.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if !h.freshRoute(ctx, id, number, token, cfg) {
		return
	}
	sum := sha256.Sum256(body)
	key := id + ":" + cmdID
	digest := hex.EncodeToString(sum[:])
	result:=1
 if h.commandOwner!=nil { var ok bool; result,ok=h.ownerExecute(ctx,id,gen,cmdID,digest,cmd);if !ok{return} } else {
 rec, execute, err := h.commandJournal.begin(key, digest, dup)
	if err != nil {
		return
	}
	if execute {
		resp, _ := h.executeCommand(ctx, sdk.CommandRequest{DeviceID: id, Command: cmd}, gen)
		if resp.OK {
			result = 0
		}
		if h.commandJournal.finish(key, result) != nil {
			return
		}
	} else {
		if !rec.Complete {
			return
		}
		result = rec.Result
	}
 }
	// ACK direct device response under token-authenticated socket. Broker chooses scoped row.
	h.mu.Lock()
	defer h.mu.Unlock()
	b = h.bound[id]
	if b == nil || b.generation != gen || b.client != client || !client.IsConnected() {
		return
	}
	payload := []byte(fmt.Sprintf(`{"result":%d}`, result))
	t := client.Publish("devices/command/response/"+cmdID, 1, false, payload)
	if !t.WaitTimeout(3*time.Second) || t.Error() != nil {
		return
	}
}
