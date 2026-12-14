package xcrypto

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"math/big"
	"testing"
	"time"
)

func TestGatewayCertificate(t *testing.T) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	const host = "gw.example.invalid"
	crt := &x509.Certificate{SerialNumber: big.NewInt(3), DNSNames: []string{host}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, crt, crt, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	alg := SignatureAlgorithm{Hash: SHA256(), KeyType: PublicKeyECDSA}
	msg := []byte("local test")
	sig, err := ecdsa.SignASN1(rand.Reader, k, alg.Hash.Sum(msg))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, domain string
		roots        *x509.CertPool
		data         []byte
		accept       bool
	}{
		{"valid", host, pool, msg, true}, {"wrongName", "wrong.example.invalid", pool, msg, false}, {"untrusted", host, x509.NewCertPool(), msg, false}, {"modified", host, pool, []byte("changed"), false}} {
		t.Run(tc.name, func(t *testing.T) {
			err := VerifyPeerAuthSignature([]*x509.Certificate{leaf}, 2, []byte(tc.domain), tc.data, sig, alg, tc.roots, false)
			if (err == nil) != tc.accept {
				t.Fatalf("unexpected result: %v", err)
			}
		})
	}
}
