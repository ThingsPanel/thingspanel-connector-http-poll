package main

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

// localTLS is operator startup configuration, never an access-point field.
// It deliberately supports one explicitly authorized private IPv4 LAN target
// with an IP SAN. It is not a general-purpose certificate bypass or trust store.
type localTLS struct {
	authority string
	host      string
	config    *tls.Config
}

func loadLocalTLS(authority, certB64 string, allowed []*net.IPNet) (*localTLS, error) {
	if authority == "" && certB64 == "" {
		return nil, nil
	}
	if authority == "" || certB64 == "" || len(certB64) > 32768 || strings.ContainsAny(authority, "\r\n\x00") {
		return nil, errors.New("invalid operator local TLS configuration")
	}
	host, port, e := net.SplitHostPort(authority)
	if e != nil || port != "443" {
		return nil, errors.New("local TLS requires a private IPv4 address and port 443")
	}
	ip, e := netip.ParseAddr(host)
	if e != nil || !ip.Is4() || !ip.IsPrivate() || ip.String() != host || len(allowed) == 0 || !destinationAllowed(net.ParseIP(host), allowed) {
		return nil, errors.New("local TLS target not in approved private IPv4 scope")
	}
	// Require a /32 operator allowance in addition to the default CIDR gate.
	exact := false
	for _, n := range allowed {
		ones, bits := n.Mask.Size()
		if bits == 32 && ones == 32 && n.Contains(net.ParseIP(host)) {
			exact = true
		}
	}
	if !exact {
		return nil, errors.New("local TLS target requires explicit /32 allowance")
	}
	raw, e := base64.StdEncoding.Strict().DecodeString(certB64)
	if e != nil {
		return nil, errors.New("invalid local TLS certificate encoding")
	}
	block, rest := pem.Decode(raw)
	if block == nil || block.Type != "CERTIFICATE" || len(block.Headers) != 0 || len(bytes.TrimSpace(rest)) != 0 || !bytes.HasPrefix(raw, []byte("-----BEGIN CERTIFICATE-----")) {
		return nil, errors.New("provide exactly one PEM certificate")
	}
	leaf, e := x509.ParseCertificate(block.Bytes)
	if e != nil || time.Now().Before(leaf.NotBefore) || !time.Now().Before(leaf.NotAfter) || !bytes.Equal(leaf.RawSubject, leaf.RawIssuer) || leaf.CheckSignature(leaf.SignatureAlgorithm, leaf.RawTBSCertificate, leaf.Signature) != nil || leaf.VerifyHostname(host) != nil {
		return nil, errors.New("local TLS requires a self-signed certificate with the exact IP SAN")
	}
	roots := x509.NewCertPool()
	roots.AddCert(leaf)
	pin := sha256.Sum256(leaf.Raw)
	cfg := &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots, ServerName: host, VerifyConnection: func(cs tls.ConnectionState) error {
		if len(cs.PeerCertificates) == 0 || sha256.Sum256(cs.PeerCertificates[0].Raw) != pin {
			return errors.New("local TLS server certificate changed")
		}
		return nil
	}}
	return &localTLS{authority: authority, host: host, config: cfg}, nil
}

// Exact host and port; unrelated endpoints continue using the original system
// roots. The local certificate never authorizes a control profile or HTTP.
func (t *localTLS) apply(c pollConfig, trans *http.Transport) error {
	if t == nil {
		return nil
	}
	u, e := url.Parse(c.Endpoint)
	if e != nil {
		return errors.New("invalid endpoint for local TLS")
	}
	authority := u.Host
	if u.Port() == "" {
		authority = net.JoinHostPort(u.Hostname(), "443")
	}
	if u.Hostname() != t.host {
		return nil
	}
	if authority != t.authority || u.Scheme != "https" || c.Auth.Type != "bearer" || c.ControlProfile != "" || u.RawQuery != "" || u.ForceQuery || u.RawPath != "" || (u.Path != "/api/v1/production" && u.Path != "/api/v1/production/inverters") || (c.Pagination.Type != "" && c.Pagination.Type != "none") {
		return errors.New("operator local TLS target allows only the two Enphase HTTPS read paths")
	}
	trans.TLSClientConfig = t.config.Clone()
	return nil
}

// Prevent other endpoint names resolving to the protected address from using
// the default transport as an alternate route. DNS is checked before dialing.
func (t *localTLS) deniedIP(c pollConfig) net.IP {
	if t == nil {
		return nil
	}
	u, e := url.Parse(c.Endpoint)
	if e != nil || u.Hostname() != t.host {
		return net.ParseIP(t.host)
	}
	return nil
}
