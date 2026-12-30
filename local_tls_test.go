package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func certFixture(t *testing.T, ip string) (tls.Certificate, string) {
	t.Helper()
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	tmpl := x509.Certificate{SerialNumber: big.NewInt(11), Subject: pkix.Name{CommonName: "synthetic"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, IPAddresses: []net.IP{net.ParseIP(ip)}}
	raw, e := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &key.PublicKey, key)
	if e != nil {
		t.Fatal(e)
	}
	return tls.Certificate{Certificate: [][]byte{raw}, PrivateKey: key}, base64.StdEncoding.EncodeToString(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: raw}))
}
func TestLocalTLSOperatorConfiguration(t *testing.T) {
	_, cert := certFixture(t, "192.168.20.30")
	_, wrong := certFixture(t, "192.168.20.31")
	exact, _ := parseAllowCIDRs("192.168.20.30/32")
	wide, _ := parseAllowCIDRs("192.168.20.0/24")
	for _, tc := range []struct {
		name, endpoint, pem string
		allow               []*net.IPNet
		ok                  bool
	}{{"disabled", "", "", nil, true}, {"approved", "192.168.20.30:443", cert, exact, true}, {"partial", "192.168.20.30:443", "", exact, false}, {"not_allowed", "192.168.20.30:443", cert, wide, false}, {"wrong_name", "192.168.20.30:443", wrong, exact, false}, {"public", "8.8.8.8:443", cert, exact, false}, {"other_port", "192.168.20.30:444", cert, exact, false}, {"bad_encoding", "192.168.20.30:443", "BAD", exact, false}} {
		t.Run(tc.name, func(t *testing.T) {
			_, e := loadLocalTLS(tc.endpoint, tc.pem, tc.allow)
			if (e == nil) != tc.ok {
				t.Fatalf("expected %v got %v", tc.ok, e)
			}
		})
	}
	cfg, e := loadLocalTLS("192.168.20.30:443", cert, exact)
	if e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		endpoint, control string
		pin, ok           bool
	}{{"https://192.168.20.30/api/v1/production", "", true, true}, {"https://192.168.20.30:443/api/v1/production/inverters", "", true, true}, {"http://192.168.20.30/api/v1/production", "", false, false}, {"https://192.168.20.30/api/v1/production", "wled", false, false}, {"https://192.168.20.31/api/v1/production", "", false, true}, {"https://192.168.20.30:444/api/v1/production", "", false, false}, {"http://192.168.20.30:80/api/v1/production", "", false, false}, {"https://192.168.20.30/other", "", false, false}, {"https://192.168.20.30/api/v1/production?a=1", "", false, false}, {"https://example.com/api/v1/production", "", false, true}} {
		trans := &http.Transport{}
		e := cfg.apply(pollConfig{Endpoint: tc.endpoint, ControlProfile: tc.control, Auth: authConfig{Type: "bearer"}}, trans)
		if (e == nil) != tc.ok || (trans.TLSClientConfig != nil) != tc.pin {
			t.Fatalf("scope %s %s %v", tc.endpoint, tc.control, e)
		}
		if trans.TLSClientConfig != nil && trans.TLSClientConfig.InsecureSkipVerify {
			t.Fatal("insecure")
		}
	}
}
func TestLocalTLSDenyAlternateResolvedIP(t *testing.T) {
	_, cert := certFixture(t, "192.168.20.30")
	allow, _ := parseAllowCIDRs("192.168.20.30/32")
	cfg, e := loadLocalTLS("192.168.20.30:443", cert, allow)
	if e != nil {
		t.Fatal(e)
	}
	if cfg.deniedIP(pollConfig{Endpoint: "https://alias.invalid/api/v1/production"}).String() != "192.168.20.30" {
		t.Fatal("alias target not denied")
	}
	if cfg.deniedIP(pollConfig{Endpoint: "https://192.168.20.30/api/v1/production"}) != nil {
		t.Fatal("intended route denied")
	}
	// Real resolver path to local loopback, no request must reach the listener.
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer ln.Close()
	c := pollConfig{TimeoutSeconds: 1}
	client := makeHTTPClientDenyIP(c, net.ParseIP("127.0.0.1"))
	resp, e := client.Get("http://localhost:" + fmt.Sprint(ln.Addr().(*net.TCPAddr).Port))
	if resp != nil {
		resp.Body.Close()
	}
	if e == nil || !strings.Contains(e.Error(), "forbidden destination address") {
		t.Fatalf("expected denial before dial: %v", e)
	}
}
func TestLocalTLSRealHandshake(t *testing.T) {
	good, cert := certFixture(t, "192.168.20.30")
	changed, _ := certFixture(t, "192.168.20.30")
	allow, _ := parseAllowCIDRs("192.168.20.30/32")
	cfg, e := loadLocalTLS("192.168.20.30:443", cert, allow)
	if e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		name string
		cert tls.Certificate
		ok   bool
	}{{"correct", good, true}, {"changed", changed, false}} {
		t.Run(tc.name, func(t *testing.T) {
			ln, e := net.Listen("tcp", "127.0.0.1:0")
			if e != nil {
				t.Fatal(e)
			}
			defer ln.Close()
			done := make(chan error, 1)
			go func() {
				c, e := ln.Accept()
				if e != nil {
					done <- e
					return
				}
				defer c.Close()
				c.SetDeadline(time.Now().Add(time.Second))
				done <- tls.Server(c, &tls.Config{Certificates: []tls.Certificate{tc.cert}}).Handshake()
			}()
			cl, e := tls.Dial("tcp", ln.Addr().String(), cfg.config)
			if cl != nil {
				cl.Close()
			}
			if (e == nil) != tc.ok {
				t.Fatalf("unexpected TLS %v", e)
			}
			if tc.ok {
				if x := sha256.Sum256(cl.ConnectionState().PeerCertificates[0].Raw); x != sha256.Sum256(good.Certificate[0]) {
					t.Fatal("wrong pin")
				}
			}
			<-done
		})
	}
}
