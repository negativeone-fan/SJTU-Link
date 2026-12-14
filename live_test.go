package main

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"
)

type blocked struct {
	calls   int
	invalid bool
}

func (b *blocked) UDP(ip net.IP, port uint16) (net.Conn, error) {
	b.calls++
	if !ip.Equal(net.IPv4(192, 0, 2, 53)) || port != 53 {
		b.invalid = true
	}
	return nil, errors.New("no tunnel")
}
func (b *blocked) Dial(_ context.Context, ip net.IP, port uint16) (net.Conn, error) {
	b.calls++
	if !ip.Equal(net.IPv4(192, 0, 2, 7)) || port != 443 {
		b.invalid = true
	}
	return nil, errors.New("no tunnel")
}
func TestNoFallback(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	b := new(blocked)
	if _, err := lookup(ctx, b, net.IPv4(192, 0, 2, 53), "www.sjtu.edu.cn"); err == nil || b.invalid || b.calls == 0 {
		t.Fatal("DNS did not fail closed")
	}
	b.calls = 0
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	if _, err := resource(ctx, b, "www.sjtu.edu.cn", net.IPv4(192, 0, 2, 7)); err == nil || b.invalid || b.calls != 1 {
		t.Fatal("HTTPS did not fail closed")
	}
}
func TestDiagnosticRedaction(t *testing.T) {
	if strings.Contains(classify(errors.New("EAP sensitive-value")).Error(), "sensitive-value") {
		t.Fatal("error details leaked")
	}
}
func TestProbeBlocksAuth(t *testing.T) {
	w := wire{probe: true}
	packet := make([]byte, 32)
	packet[22] = 35
	if _, e := w.Write(packet); e == nil || !w.advanced.Load() {
		t.Fatal("probe failed to block auth")
	}
}
