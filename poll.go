package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const maxBody = 4 << 20
const maxRecords = 10000

type authConfig struct {
	Type       string `json:"type"`
	Username   string `json:"username,omitempty"`
	Password   string `json:"password,omitempty"`
	Token      string `json:"token,omitempty"`
	HeaderName string `json:"header_name,omitempty"`
}

// weightedTerm is deliberately not an expression language. It can only read a
// finite numeric JSON pointer, optionally apply a source-specific upper-limit
// zero substitution, and multiply it by a bounded explicit coefficient.
type weightedTerm struct {
	Path            string   `json:"path"`
	Weight          *float64 `json:"weight"`
	UpperBoundPath  string   `json:"upper_bound_path,omitempty"`
	AboveUpperBound string   `json:"above_upper_bound,omitempty"`
}
type fieldConfig struct {
	Key           string         `json:"key"`
	Path          string         `json:"path,omitempty"`
	SumPaths      []string       `json:"sum_paths,omitempty"`
	WeightedTerms []weightedTerm `json:"weighted_terms,omitempty"`
	Scale         *float64       `json:"scale,omitempty"`
	Offset        float64        `json:"offset,omitempty"`
	Unit          string         `json:"unit,omitempty"`
	Required      *bool          `json:"required,omitempty"`
}
type paginationConfig struct {
	Type           string `json:"type,omitempty"`
	PageParam      string `json:"page_param,omitempty"`
	StartPage      int    `json:"start_page,omitempty"`
	MaxPages       int    `json:"max_pages,omitempty"`
	NextCursorPath string `json:"next_cursor_path,omitempty"`
	CursorParam    string `json:"cursor_param,omitempty"`
	HasMorePath    string `json:"has_more_path,omitempty"`
}
type pollConfig struct {
	Endpoint        string           `json:"endpoint"`
	Auth            authConfig       `json:"auth"`
	IntervalSeconds int              `json:"interval_seconds"`
	TimeoutSeconds  int              `json:"timeout_seconds,omitempty"`
	RecordsPath     string           `json:"records_path"`
	DeviceIDPath    string           `json:"device_id_path,omitempty"`
	StaticDeviceID  string           `json:"static_device_id,omitempty"`
	NamePath        string           `json:"name_path,omitempty"`
	Fields          []fieldConfig    `json:"fields"`
	Pagination      paginationConfig `json:"pagination,omitempty"`
	TimestampPath   string           `json:"timestamp_path,omitempty"`
	TimestampMode   string           `json:"timestamp_mode,omitempty"`
	SuccessPath     string           `json:"success_path,omitempty"`
	SuccessValue    string           `json:"success_value,omitempty"`
}
type sample struct {
	ID       string
	Name     string
	Values   map[string]any
	Observed time.Time
	Err      error
}
type pollError struct {
	reason     string
	retryAfter time.Duration
}

func (e *pollError) Error() string { return e.reason }

func parseConfig(voucher map[string]any) (pollConfig, error) {
	var c pollConfig
	val, ok := voucher["poll_config"]
	if !ok {
		return c, errors.New("poll_config is required")
	}
	var raw []byte
	switch v := val.(type) {
	case string:
		raw = []byte(v)
	default:
		var err error
		raw, err = json.Marshal(v)
		if err != nil {
			return c, errors.New("invalid poll_config")
		}
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return c, errors.New("invalid poll_config fields or syntax")
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return c, errors.New("poll_config must contain one JSON object")
	}
	// Tenant credentials are separate password fields for UI use. Nested auth
	// is also accepted for imports, but must never be returned in discovery data.
	if v, ok := voucher["auth_type"].(string); ok && strings.TrimSpace(v) != "" {
		c.Auth = authConfig{Type: v, Username: value(voucher, "auth_username"), Password: secret(voucher, "auth_password"), Token: secret(voucher, "auth_token"), HeaderName: value(voucher, "auth_header_name")}
	}
	if err := c.validate(); err != nil {
		return c, err
	}
	return c, nil
}

var fieldKey = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,63}$`)
var headerToken = regexp.MustCompile("^[A-Za-z0-9-]{1,64}$")

func (c *pollConfig) validate() error {
	u, err := url.Parse(c.Endpoint)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Fragment != "" {
		return errors.New("endpoint must be absolute HTTP(S), without user info or fragment")
	}
	if ip := net.ParseIP(u.Hostname()); ip != nil && blockedAddress(ip) {
		return errors.New("endpoint address is forbidden")
	}
	for k := range u.Query() {
		k = strings.ToLower(k)
		if strings.Contains(k, "token") || strings.Contains(k, "password") || strings.Contains(k, "api_key") || strings.Contains(k, "secret") {
			return errors.New("credentials must not be in endpoint query")
		}
	}
	if c.IntervalSeconds == 0 {
		c.IntervalSeconds = 15
	}
	if c.TimeoutSeconds == 0 {
		c.TimeoutSeconds = 5
	}
	if c.IntervalSeconds < 5 || c.IntervalSeconds > 86400 || c.TimeoutSeconds < 1 || c.TimeoutSeconds > 30 {
		return errors.New("interval_seconds must be 5..86400; timeout_seconds 1..30")
	}
	if c.Auth.Type == "" {
		c.Auth.Type = "none"
	}
	switch c.Auth.Type {
	case "none":
	case "basic":
		if c.Auth.Username == "" || strings.Contains(c.Auth.Username, ":") || c.Auth.Password == "" {
			return errors.New("basic auth requires username and password")
		}
	case "bearer":
		if c.Auth.Token == "" {
			return errors.New("bearer auth requires token")
		}
	case "header":
		if !headerToken.MatchString(c.Auth.HeaderName) || c.Auth.Token == "" {
			return errors.New("header auth requires a valid header_name and token")
		}
		switch strings.ToLower(c.Auth.HeaderName) {
		case "host", "cookie", "set-cookie", "content-length", "transfer-encoding", "connection", "proxy-authorization", "proxy-authenticate", "accept", "user-agent", "referer", "origin":
			return errors.New("forbidden auth header")
		}
	default:
		return errors.New("unsupported auth type")
	}
	if strings.ContainsAny(c.Auth.Username+c.Auth.Password+c.Auth.Token, "\r\n") {
		return errors.New("credentials may not contain line breaks")
	}
	c.StaticDeviceID = strings.TrimSpace(c.StaticDeviceID)
	if len(c.StaticDeviceID) > 256 {
		return errors.New("static_device_id too long")
	}
	if (c.DeviceIDPath == "") == (c.StaticDeviceID == "") {
		return errors.New("provide exactly one of device_id_path or static_device_id")
	}
	for _, p := range []string{c.RecordsPath, c.DeviceIDPath, c.NamePath, c.TimestampPath, c.SuccessPath, c.Pagination.NextCursorPath, c.Pagination.HasMorePath} {
		if !validPointer(p) {
			return errors.New("invalid JSON pointer")
		}
	}
	if (c.SuccessPath == "") != (c.SuccessValue == "") {
		return errors.New("success_path and success_value must be provided together")
	}
	if c.TimestampPath != "" {
		if c.TimestampMode == "" {
			c.TimestampMode = "rfc3339"
		}
		switch c.TimestampMode {
		case "rfc3339", "unix", "unix_ms":
		default:
			return errors.New("unsupported timestamp mode")
		}
	}
	if len(c.Fields) == 0 || len(c.Fields) > 128 {
		return errors.New("provide 1..128 mapping fields")
	}
	keys := map[string]bool{}
	for _, f := range c.Fields {
		if !fieldKey.MatchString(f.Key) || f.Key == "observed_at" || keys[f.Key] || !validPointer(f.Path) || !finite(f.Offset) || (f.Scale != nil && !finite(*f.Scale)) {
			return errors.New("invalid or duplicate field mapping")
		}
		if len(f.SumPaths) > 16 || (len(f.SumPaths) > 0 && f.Path != "") {
			return errors.New("sum_paths requires 1..16 pointers and no path")
		}
		for _, p := range f.SumPaths {
			if !validPointer(p) {
				return errors.New("invalid sum pointer")
			}
		}
		if (f.WeightedTerms != nil && len(f.WeightedTerms) == 0) || len(f.WeightedTerms) > 16 || (len(f.WeightedTerms) > 0 && (f.Path != "" || len(f.SumPaths) > 0)) {
			return errors.New("weighted_terms requires 1..16 terms and excludes path/sum_paths")
		}
		termPaths := map[string]bool{}
		for _, term := range f.WeightedTerms {
			if term.Path == "" || !validPointer(term.Path) || termPaths[term.Path] || term.Weight == nil || !finite(*term.Weight) || *term.Weight == 0 || math.Abs(*term.Weight) > 1e6 {
				return errors.New("invalid weighted term")
			}
			termPaths[term.Path] = true
			if term.UpperBoundPath == "" {
				if term.AboveUpperBound != "" {
					return errors.New("weighted term substitution requires upper_bound_path")
				}
			} else if !validPointer(term.UpperBoundPath) || term.UpperBoundPath == term.Path || term.AboveUpperBound != "zero" {
				return errors.New("weighted term upper bound requires explicit zero substitution")
			}
		}
		keys[f.Key] = true
	}
	p := &c.Pagination
	if p.Type == "" {
		p.Type = "none"
	}
	if p.Type == "none" {
		return nil
	}
	if c.StaticDeviceID != "" {
		return errors.New("pagination requires device_id_path")
	}
	if p.MaxPages == 0 {
		p.MaxPages = 10
	}
	if p.MaxPages < 1 || p.MaxPages > 50 {
		return errors.New("max_pages must be 1..50")
	}
	switch p.Type {
	case "page":
		if p.PageParam == "" {
			p.PageParam = "page"
		}
		if p.StartPage < 0 || p.StartPage > 1_000_000 {
			return errors.New("invalid start_page")
		}
		if p.HasMorePath == "" {
			return errors.New("page pagination requires has_more_path")
		}
	case "cursor":
		if p.CursorParam == "" {
			p.CursorParam = "cursor"
		}
		if p.NextCursorPath == "" {
			return errors.New("cursor pagination requires next_cursor_path")
		}
	default:
		return errors.New("unsupported pagination type")
	}
	for _, key := range []string{p.PageParam, p.CursorParam} {
		if key != "" && !headerToken.MatchString(key) {
			return errors.New("invalid pagination query parameter")
		}
	}
	return nil
}
func blockedAddress(ip net.IP) bool {
	return ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified()
}
func validPointer(p string) bool {
	if p == "" {
		return true
	}
	if !strings.HasPrefix(p, "/") {
		return false
	}
	for i := 0; i < len(p); i++ {
		if p[i] == '~' {
			if i+1 >= len(p) || (p[i+1] != '0' && p[i+1] != '1') {
				return false
			}
			i++
		}
	}
	return true
}
func lookup(record any, path string) (any, bool) {
	cur := record
	if path == "" {
		return cur, true
	}
	for _, part := range strings.Split(path[1:], "/") {
		key := strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		switch x := cur.(type) {
		case map[string]any:
			var ok bool
			cur, ok = x[key]
			if !ok {
				return nil, false
			}
		case []any:
			if key == "" || (len(key) > 1 && key[0] == '0') {
				return nil, false
			}
			i, err := strconv.Atoi(key)
			if err != nil || i < 0 || i >= len(x) {
				return nil, false
			}
			cur = x[i]
		default:
			return nil, false
		}
	}
	return cur, true
}
func scalarID(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		n := strings.TrimSpace(x)
		return n, n != "" && len(n) <= 256
	case json.Number:
		if _, err := x.Int64(); err != nil {
			return "", false
		}
		return string(x), len(x) <= 256
	}
	return "", false
}
func finite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }
func numeric(v any) (float64, bool) {
	switch x := v.(type) {
	case json.Number:
		n, e := x.Float64()
		return n, e == nil && finite(n)
	case float64:
		return x, finite(x)
	case string:
		n, e := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return n, e == nil && finite(n)
	}
	return 0, false
}
func secret(voucher map[string]any, key string) string { v, _ := voucher[key].(string); return v }
func groupKey(c pollConfig) string {
	b, _ := json.Marshal(c)
	v := sha256.Sum256(b)
	return hex.EncodeToString(v[:])
}
func deviceNumber(c pollConfig, id string) string {
	// Keep platform IDs stable across credential rotation and mapping changes.
	u, _ := url.Parse(c.Endpoint)
	source := strings.ToLower(u.Scheme+"://"+u.Host) + u.EscapedPath()
	h := sha256.Sum256([]byte(source + "\x00" + c.Auth.Username + "\x00" + id))
	return "http-" + hex.EncodeToString(h[:12])
}
func timestamp(record any, c pollConfig, observed time.Time) (time.Time, error) {
	if c.TimestampPath == "" {
		return observed.UTC(), nil
	}
	v, ok := lookup(record, c.TimestampPath)
	if !ok || v == nil {
		return time.Time{}, errors.New("missing timestamp")
	}
	if c.TimestampMode == "rfc3339" {
		s, ok := v.(string)
		if !ok {
			return time.Time{}, errors.New("invalid timestamp")
		}
		t, err := time.Parse(time.RFC3339Nano, s)
		if err != nil {
			return time.Time{}, errors.New("invalid timestamp")
		}
		return t.UTC(), nil
	}
	n, ok := numeric(v)
	if !ok || n < 0 || n > 253402300799999 {
		return time.Time{}, errors.New("invalid timestamp")
	}
	if c.TimestampMode == "unix_ms" {
		n /= 1000
	}
	if n > 253402300799 {
		return time.Time{}, errors.New("invalid timestamp")
	}
	sec, frac := math.Modf(n)
	return time.Unix(int64(sec), int64(frac*1e9)).UTC(), nil
}
func mapSample(record any, c pollConfig, observed time.Time) (sample, error) {
	s := sample{ID: c.StaticDeviceID, Values: map[string]any{}}
	if c.DeviceIDPath != "" {
		v, ok := lookup(record, c.DeviceIDPath)
		if !ok {
			return s, errors.New("missing device ID")
		}
		s.ID, ok = scalarID(v)
		if !ok {
			return s, errors.New("invalid device ID")
		}
	}
	s.Name = s.ID
	if c.NamePath != "" {
		if v, ok := lookup(record, c.NamePath); ok {
			if n, ok := v.(string); ok && n != "" && len(n) <= 256 {
				s.Name = n
			}
		}
	}
	// Keep identity for discovery / offline status on invalid data.
	s.Observed, s.Err = timestamp(record, c, observed)
	if s.Err != nil {
		return s, nil
	}
	for _, f := range c.Fields {
		v, ok := lookup(record, f.Path)
		invalid := !ok || v == nil
		if len(f.SumPaths) > 0 {
			total := float64(0)
			invalid = false
			for _, path := range f.SumPaths {
				item, exists := lookup(record, path)
				n, valid := numeric(item)
				if !exists || !valid {
					invalid = true
					break
				}
				total += n
			}
			if !finite(total) {
				invalid = true
			}
			v = total
		}
		if len(f.WeightedTerms) > 0 {
			total := float64(0)
			invalid = false
			for _, term := range f.WeightedTerms {
				item, exists := lookup(record, term.Path)
				n, valid := numeric(item)
				if !exists || !valid || term.Weight == nil {
					invalid = true
					break
				}
				if term.UpperBoundPath != "" {
					upperItem, upperExists := lookup(record, term.UpperBoundPath)
					upper, upperValid := numeric(upperItem)
					if !upperExists || !upperValid || term.AboveUpperBound != "zero" || upper <= 0 {
						invalid = true
						break
					}
					// A valid numeric above-limit value is a documented source
					// sentinel only when the mapping explicitly opts into zero.
					if n > upper {
						n = 0
					}
				}
				weighted := n * *term.Weight
				total += weighted
				if !finite(weighted) || !finite(total) {
					invalid = true
					break
				}
			}
			v = total
		}
		if !invalid {
			if f.Scale != nil || f.Offset != 0 || f.Unit != "" {
				n, valid := numeric(v)
				if !valid {
					invalid = true
				} else {
					scale := float64(1)
					if f.Scale != nil {
						scale = *f.Scale
					}
					n = n*scale + f.Offset
					if !finite(n) {
						invalid = true
					} else {
						v = n
					}
				}
			} else {
				switch x := v.(type) {
				case json.Number:
					n, valid := numeric(x)
					if !valid {
						invalid = true
					} else {
						v = n
					}
				case string:
					if len(x) > 4096 {
						invalid = true
					}
				case bool, float64:
				default:
					invalid = true
				}
			}
		}
		if invalid {
			if f.Required == nil || *f.Required {
				s.Err = fmt.Errorf("missing/invalid required field %s", f.Key)
				return s, nil
			}
			continue
		}
		s.Values[f.Key] = v
	}
	if len(s.Values) == 0 {
		s.Err = errors.New("no valid fields")
	}
	return s, nil
}
func parseAllowCIDRs(raw string) ([]*net.IPNet, error) {
	var networks []*net.IPNet
	for _, v := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\n' }) {
		_, n, err := net.ParseCIDR(v)
		if err != nil {
			return nil, errors.New("HTTP_POLL_ALLOWED_CIDRS contains invalid CIDR")
		}
		bits, _ := n.Mask.Size()
		if bits == 0 {
			return nil, errors.New("HTTP_POLL_ALLOWED_CIDRS may not include universal /0")
		}
		networks = append(networks, n)
	}
	return networks, nil
}
func destinationAllowed(ip net.IP, networks []*net.IPNet) bool {
	if blockedAddress(ip) {
		return false
	}
	if len(networks) == 0 {
		return true
	} // local standalone mock mode only
	for _, n := range networks {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}
func makeHTTPClient(c pollConfig, networks ...*net.IPNet) *http.Client {
	dialer := &net.Dialer{Timeout: time.Duration(c.TimeoutSeconds) * time.Second}
	return &http.Client{
		Timeout: time.Duration(c.TimeoutSeconds) * time.Second,
		Transport: &http.Transport{
			Proxy: nil,
			DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
				host, port, err := net.SplitHostPort(address)
				if err != nil {
					return nil, errors.New("invalid endpoint address")
				}
				ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
				if err != nil {
					return nil, errors.New("endpoint DNS failed")
				}
				for _, ip := range ips {
					if !destinationAllowed(ip.IP, networks) {
						return nil, errors.New("forbidden destination address")
					}
				}
				for _, ip := range ips {
					conn, e := dialer.DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
					if e == nil {
						return conn, nil
					}
				}
				return nil, errors.New("endpoint connection failed")
			},
			MaxIdleConns: 4, MaxIdleConnsPerHost: 2, IdleConnTimeout: 30 * time.Second,
		},
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
	}
}
func fetch(ctx context.Context, client *http.Client, c pollConfig, u *url.URL, now time.Time) (any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errors.New("invalid HTTP request")
	}
	req.Header.Set("Accept", "application/json")
	switch c.Auth.Type {
	case "basic":
		req.SetBasicAuth(c.Auth.Username, c.Auth.Password)
	case "bearer":
		req.Header.Set("Authorization", "Bearer "+c.Auth.Token)
	case "header":
		req.Header.Set(c.Auth.HeaderName, c.Auth.Token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, errors.New("HTTP poll failed (network/timeout/TLS)")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		e := &pollError{reason: fmt.Sprintf("HTTP status %d", resp.StatusCode)}
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable {
			retry := strings.TrimSpace(resp.Header.Get("Retry-After"))
			if n, err := strconv.Atoi(retry); err == nil && n > 0 && n <= 86400 {
				e.retryAfter = time.Duration(n) * time.Second
			} else if t, err := http.ParseTime(retry); err == nil && t.After(now) {
				e.retryAfter = t.Sub(now)
			}
		}
		return nil, e
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil || len(raw) > maxBody {
		return nil, errors.New("response read/size limit")
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	var doc any
	if err := dec.Decode(&doc); err != nil {
		return nil, errors.New("invalid JSON response")
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return nil, errors.New("trailing JSON response data")
	}
	return doc, nil
}
func poll(ctx context.Context, c pollConfig, client *http.Client, now time.Time) ([]sample, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	u, _ := url.Parse(c.Endpoint)
	p := c.Pagination
	pages := 1
	if p.Type != "none" {
		pages = p.MaxPages
	}
	seenIDs := map[string]bool{}
	seenCursor := map[string]bool{}
	var out []sample
	for page := 0; page < pages; page++ {
		if page > 0 {
			// Even a paged endpoint must not be hammered; use one second between requests.
			timer := time.NewTimer(time.Second)
			select {
			case <-timer.C:
			case <-ctx.Done():
				timer.Stop()
				return nil, ctx.Err()
			}
		}
		if p.Type == "page" {
			q := u.Query()
			q.Set(p.PageParam, strconv.Itoa(p.StartPage+page))
			u.RawQuery = q.Encode()
		}
		doc, err := fetch(ctx, client, c, u, now)
		if err != nil {
			return nil, err
		}
		if c.SuccessPath != "" {
			raw, ok := lookup(doc, c.SuccessPath)
			v, valid := raw.(string)
			if !ok || !valid || v != c.SuccessValue {
				return nil, errors.New("application response reported unsuccessful status")
			}
		}
		records, ok := lookup(doc, c.RecordsPath)
		if !ok || records == nil {
			return nil, errors.New("records_path not found")
		}
		list, ok := records.([]any)
		if !ok {
			if _, ok := records.(map[string]any); !ok {
				return nil, errors.New("records must be object or array")
			}
			list = []any{records}
		}
		if c.StaticDeviceID != "" && len(list) != 1 {
			return nil, errors.New("static identity requires one record")
		}
		if len(out)+len(list) > maxRecords {
			return nil, errors.New("record count limit")
		}
		for _, record := range list {
			s, err := mapSample(record, c, now)
			if err != nil {
				return nil, err
			}
			if seenIDs[s.ID] {
				return nil, errors.New("duplicate device identity")
			}
			seenIDs[s.ID] = true
			out = append(out, s)
		}
		switch p.Type {
		case "none":
			return out, nil
		case "page":
			v, ok := lookup(doc, p.HasMorePath)
			more, valid := v.(bool)
			if !ok || !valid {
				return nil, errors.New("missing or invalid has_more_path")
			}
			if !more {
				return out, nil
			}
		case "cursor":
			v, ok := lookup(doc, p.NextCursorPath)
			if !ok {
				return nil, errors.New("next cursor path not found")
			}
			if v == nil || v == "" {
				return out, nil
			}
			cursor, ok := scalarID(v)
			if !ok {
				return nil, errors.New("invalid next cursor")
			}
			if seenCursor[cursor] {
				return nil, errors.New("cursor loop")
			}
			seenCursor[cursor] = true
			q := u.Query()
			q.Set(p.CursorParam, cursor)
			u.RawQuery = q.Encode()
		}
	}
	return nil, errors.New("pagination exceeded max_pages")
}
