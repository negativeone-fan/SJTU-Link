package peap

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"math/big"
	"strings"
	"testing"
	"time"
)

func TestLocalTLS(t *testing.T) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	crt := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{"aaa.example.invalid"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, crt, crt, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, host, want string
		trust            bool
	}{{"trusted", "@aaa.example.invalid", "", true}, {"wrongName", "@wrong.example.invalid", "not wrong.example.invalid", true}, {"unknownIssuer", "@aaa.example.invalid", "unknown authority", false}} {
		t.Run(tc.name, func(t *testing.T) {
			roots := x509.NewCertPool()
			if tc.trust {
				roots.AddCert(parsed)
			}
			e, err := NewEngine(tc.host, Options{}, roots)
			if err != nil {
				t.Fatal(err)
			}
			defer e.peer.Close()
			defer e.client.NetConn().Close()
			deadline := time.Now().Add(3 * time.Second)
			e.peer.SetDeadline(deadline)
			e.client.SetDeadline(deadline)
			server := tls.Server(e.peer, &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: k}}, MinVersion: tls.VersionTLS12})
			done := make(chan error, 1)
			go func() { done <- server.Handshake() }()
			err = e.client.Handshake()
			other := <-done
			if tc.want == "" {
				if err != nil || other != nil {
					t.Fatalf("handshake: %v, %v", err, other)
				}
				if err = e.VerifyServerIdentity(tc.host); err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("unexpected result %v", err)
			}
		})
	}
}
