package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func proxy(ctx context.Context, l net.Listener, r *router) {
	slots := make(chan struct{}, 16)
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		select {
		case slots <- struct{}{}:
			go func() { defer func() { <-slots }(); handle(ctx, c, r) }()
		default:
			c.Close()
		}
	}
}
func handle(ctx context.Context, c net.Conn, r *router) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	b := make([]byte, 256)
	read := func(k int) bool { _, err := io.ReadFull(c, b[:k]); return err == nil }
	reply := func(code byte) { c.Write([]byte{5, code, 0, 1, 0, 0, 0, 0, 0, 0}) }
	if !read(2) || b[0] != 5 {
		return
	}
	size := int(b[1])
	if !read(size) || !bytes.Contains(b[:size], []byte{0}) {
		c.Write([]byte{5, 255})
		return
	}
	c.Write([]byte{5, 0})
	if !read(4) || b[0] != 5 || b[2] != 0 {
		return
	}
	if b[1] != 1 {
		reply(7)
		return
	}
	var host string
	switch b[3] {
	case 3:
		if !read(1) {
			return
		}
		size = int(b[0])
		if !read(size) {
			return
		}
		host = strings.TrimSuffix(strings.ToLower(string(b[:size])), ".")
	default:
		reply(8)
		return
	}
	if !read(2) {
		return
	}
	port := binary.BigEndian.Uint16(b)
	if !allowed(host, port) {
		reply(2)
		return
	}
	path := r.active.Load()
	if path == nil || path.ctx.Err() != nil {
		reply(3)
		return
	}
	stop := context.AfterFunc(path.ctx, func() { c.Close() })
	defer stop()
	c.SetDeadline(time.Now().Add(20 * time.Second))
	d, cancel := context.WithTimeout(path.ctx, 18*time.Second)
	defer cancel()
	var ip net.IP
	seen := map[string]bool{}
	for _, server := range path.servers {
		if server.To4() == nil || !server.IsGlobalUnicast() || seen[server.String()] {
			continue
		}
		seen[server.String()] = true
		q, end := context.WithTimeout(d, 3500*time.Millisecond)
		answer, err := lookup(q, path.n, server, host)
		end()
		if err == nil {
			ip = answer
			fmt.Println("tunnel DNS", server, host)
			break
		}
	}
	if ip == nil {
		reply(4)
		return
	}
	upstream, err := path.n.Dial(d, ip, port)
	if err != nil {
		reply(5)
		return
	}
	defer upstream.Close()
	closeRemote := context.AfterFunc(path.ctx, func() { upstream.Close() })
	defer closeRemote()
	reply(0)
	c.SetDeadline(time.Time{})
	go func() {
		io.Copy(upstream, c)
		if half, ok := upstream.(interface{ CloseWrite() error }); ok {
			half.CloseWrite()
		} else {
			upstream.Close()
		}
	}()
	io.Copy(c, upstream)
}
func allowed(host string, port uint16) bool {
	if port != 443 || len(host) > 253 {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	// Only the exact verification origin used by ACM and Wiley.
	if host == "challenges.cloudflare.com" || host == "brunhild.challenges.cloudflare.com" {
		return true
	}
	for _, domain := range []string{"sjtu.edu.cn", "sciencedirect.com", "elsevier.com", "scopus.com", "ieee.org", "springer.com", "springernature.com", "wiley.com", "acm.org", "nature.com", "sciencedirectassets.com"} {
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return true
		}
	}
	return false
}
func campus(ctx context.Context, addr string) bool {
	tr := &http.Transport{Proxy: http.ProxyURL(&url.URL{Scheme: "socks5h", Host: addr}), DisableKeepAlives: true}
	defer tr.CloseIdleConnections()
	q, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(q, "HEAD", "https://www.sjtu.edu.cn/", nil)
	res, err := tr.RoundTrip(req)
	if err != nil {
		return false
	}
	res.Body.Close()
	fmt.Println("campus HTTPS", res.StatusCode)
	return res.StatusCode == 200
}
