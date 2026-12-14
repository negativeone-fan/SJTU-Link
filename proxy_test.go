package main

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"
)

func TestReconnect(t *testing.T) {
	calls := 0
	fatal := errors.New("auth rejected")
	err := supervise(context.Background(), func() error {
		calls++
		switch calls {
		case 1:
			return disconnected
		case 2:
			return temporary
		default:
			return fatal
		}
	}, time.Millisecond)
	if calls != 3 || err != fatal {
		t.Fatal("incorrect reconnect or auth retry")
	}
}
func TestOffline(t *testing.T) {
	for _, test := range []struct {
		host string
		code byte
	}{{"www.sjtu.edu.cn", 3}, {"www.sciencedirect.com", 3}, {"sciencedirect.com.invalid", 2}, {"127.0.0.1", 2}, {"www.sii.edu.cn", 2}, {"evil-sjtu.edu.cn", 2}} {
		a, b := net.Pipe()
		go handle(context.Background(), b, new(router))
		a.SetDeadline(time.Now().Add(time.Second))
		a.Write([]byte{5, 1, 0})
		reply := make([]byte, 10)
		io.ReadFull(a, reply[:2])
		a.Write(append(append([]byte{5, 1, 0, 3, byte(len(test.host))}, test.host...), 1, 187))
		if _, err := io.ReadFull(a, reply); err != nil || reply[1] != test.code {
			t.Fatal(test.host, reply, err)
		}
		a.Close()
	}
}

func TestChallengeOrigin(t *testing.T) {
	if !allowed("challenges.cloudflare.com", 443) || !allowed("brunhild.challenges.cloudflare.com", 443) {
		t.Fatal("verification origin blocked")
	}
	for _, h := range []string{"cloudflare.com", "other.cloudflare.com", "x.challenges.cloudflare.com", "challenges.cloudflare.com.fake"} {
		if allowed(h, 443) {
			t.Fatal("overbroad origin", h)
		}
	}
	if allowed("challenges.cloudflare.com", 80) {
		t.Fatal("port")
	}
}
