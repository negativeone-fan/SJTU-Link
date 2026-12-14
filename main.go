package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"github.com/wsm25/swan"
	"net"
	"os"
	"os/signal"
	"github.com/negativeone-fan/SJTU-Link/internal/profile"
	"github.com/negativeone-fan/SJTU-Link/stack"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

type wire struct {
	conn     *net.UDPConn
	probe    bool
	advanced atomic.Bool
}

func (w *wire) Close() error { return w.conn.Close() }
func (w *wire) Read(b []byte) (int, error) {
	w.conn.SetReadDeadline(time.Now().Add(250 * time.Millisecond))
	n, err := w.conn.Read(b)
	if os.IsTimeout(err) {
		b[0] = 255
		return 1, nil
	}

	return n, err
}
func (w *wire) Write(b []byte) (int, error) {
	if w.probe {
		if len(b) < 32 || binary.BigEndian.Uint32(b) != 0 || b[22] != 34 {
			if len(b) >= 32 && b[22] == 35 {
				w.advanced.Store(true)
			}
			return 0, errors.New("preflight stopped before identity")
		}
	}
	return w.conn.Write(b)
}
func classify(err error) error {
	s := strings.ToLower(err.Error())
	for _, k := range []string{"no_proposal_chosen", "no proposal", "invalid_ke_payload", "invalid ke", "gateway digital signature", "rightid mismatch", "certificate", "signature", "timed out", "deadline exceeded", "authentication failed", "peap", "eap", "proposal", "timeout", "ike_sa_init", "ike_auth", "connection refused", "operation not permitted"} {
		if strings.Contains(s, k) {
			return fmt.Errorf("session failed (%s)", k)
		}
	}
	return errors.New("session failed (unclassified, details suppressed)")
}

type route struct {
	ctx     context.Context
	n       network
	servers []net.IP
	drop    func()
}
type router struct{ active atomic.Pointer[route] }

var disconnected = errors.New("tunnel disconnected")
var temporary = errors.New("gateway temporarily unavailable")

func transient(err error) error {
	safe := classify(err)
	for _, v := range []string{"timed out", "deadline exceeded", "timeout", "connection refused"} {
		if strings.Contains(safe.Error(), "("+v+")") {
			return temporary
		}
	}
	return safe
}
func session(parent context.Context, r *router, online func(*route)) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	deadline := time.AfterFunc(45*time.Second, cancel)
	defer deadline.Stop()
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip4", profile.Gateway)
	if err != nil || len(ips) == 0 {
		return temporary
	}
	ip := ips[0].To4()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip[0] == 198 && (ip[1] == 18 || ip[1] == 19) {
		return errors.New("non-public gateway address")
	}
	fmt.Println("student gateway", ip, "UDP 4500")
	c, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: ip, Port: 4500})
	if err != nil {
		return transient(err)
	}
	defer c.Close()
	w := &wire{conn: c, probe: false}
	cfg, err := profile.Student(ip)
	if err != nil {
		return err
	}
	cfg.LocalIP = c.LocalAddr().(*net.UDPAddr).IP
	suite := "aes256gcm16-prfsha512-curve25519,aes256gcm16-prfsha256-curve25519,aes128gcm16-prfsha256-curve25519,aes256-sha256-prfsha256-curve25519,aes128-sha256-prfsha256-curve25519"
	cfg.IKEProposals, cfg.ESPProposals, err = swan.ParseStrongswanProposals(suite, suite)
	if err != nil {
		return err
	}
	cfg.Timeouts.MaxRetries = 2
	cfg.IDI = "ipv4:" + cfg.LocalIP.String()
	if err := load(&cfg); err != nil {
		return err
	}
	s, err := swan.NewSession(w, &cfg)
	if err != nil {
		return classify(err)
	}
	defer s.Stop(context.Background())
	t, err := s.Start(ctx)
	if err != nil {
		return transient(err)
	}
	deadline.Stop()
	defer t.Close()
	a := t.Assigned()
	if a.InternalIPv4.To4() == nil || !a.InternalIPv4.IsGlobalUnicast() {
		return errors.New("no virtual IPv4")
	}
	n := stack.New(a.InternalIPv4)
	defer n.Close()
	servers := append(a.DNS4, net.ParseIP("202.120.2.101"), net.ParseIP("202.112.26.40"))
	path := &route{ctx, n, servers, func() { c.Close() }}
	var pumps sync.WaitGroup
	pumps.Add(2)
	go func() {
		defer pumps.Done()
		defer cancel()
		n.Output(ctx, func(b []byte) error { _, err := t.Write(b); return err })
	}()
	go func() {
		defer pumps.Done()
		defer cancel()
		for {
			b := make([]byte, 2048)
			k, err := t.Read(b)
			if err != nil {
				return
			}
			n.Input(b[:k])
		}
	}()
	r.active.Store(path)
	online(path)
	select {
	case <-ctx.Done():
	case <-t.Done():
	case <-s.Done():
	}
	r.active.Store(nil)
	cancel()
	t.Close()
	pumps.Wait()
	return disconnected
}
func supervise(ctx context.Context, attempt func() error, delay time.Duration) error {
	streak := 0
	for ctx.Err() == nil {
		start := time.Now()
		err := attempt()
		if ctx.Err() != nil {
			return nil
		}
		if err != disconnected && err != temporary {
			return err
		}
		if time.Since(start) > time.Minute {
			streak = 0
		}
		streak++
		if streak > 5 {
			return errors.New("reconnect limit reached")
		}
		wait := delay << (streak - 1)
		fmt.Println("offline; retry in", wait)
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(wait):
		}
	}
	return nil
}
func main() {
	if len(os.Args) < 2 || len(os.Args) > 3 || (os.Args[1] != "serve" && os.Args[1] != "reconnect-test") {
		fmt.Fprintln(os.Stderr, "usage: sjtu-proxy serve [port] | reconnect-test")
		os.Exit(2)
	}
	port := 0
	if len(os.Args) == 3 {
		v, e := strconv.Atoi(os.Args[2])
		if e != nil || v < 1024 || v > 65535 {
			os.Exit(2)
		}
		port = v
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ln, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
	if err != nil {
		fmt.Fprintln(os.Stderr, "loopback port unavailable")
		os.Exit(1)
	}
	defer ln.Close()
	r := new(router)
	go proxy(ctx, ln, r)
	count := 0
	passed := false
	online := func(p *route) {
		count++
		fmt.Printf("READY %s session=%d\n", ln.Addr(), count)
		if os.Args[1] == "reconnect-test" {
			if !campus(ctx, ln.Addr().String()) {
				fmt.Println("FAIL campus check")
				stop()
				return
			}
			if count == 1 {
				fmt.Println("TEST closing this session's UDP socket")
				p.drop()
			} else {
				passed = true
				fmt.Println("PASS same listener after reconnect")
				stop()
			}
		}
	}
	err = supervise(ctx, func() error { return session(ctx, r, online) }, 2*time.Second)
	ln.Close()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if os.Args[1] == "reconnect-test" && !passed {
		os.Exit(1)
	}
}
