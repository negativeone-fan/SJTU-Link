package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"

	"github.com/wsm25/swan"
	"net"
	"net/http"
	"os/exec"
	"os/user"

	"sync/atomic"
)

func credential(service string) (string, error) {
	u, err := user.Current()
	if err != nil {
		return "", errors.New("local user unavailable")
	}
	cmd := exec.Command("/usr/bin/security", "find-generic-password", "-a", u.Username, "-s", service, "-w")
	data, err := cmd.Output()
	defer clear(data)
	if err != nil {
		return "", errors.New("credential unavailable: " + service)
	}
	data = bytes.TrimSuffix(data, []byte{'\n'})
	if len(data) == 0 || bytes.ContainsAny(data, "\x00\r\n") {
		return "", errors.New("empty or multiline credential")
	}
	return string(data), nil
}
func load(c *swan.Config) error {
	name, err := credential("sjtu-link.username")
	if err != nil {
		return err
	}
	pass, err := credential("sjtu-link.password")
	if err != nil {
		return err
	}
	// IKE IDi uses the local address. Only the EAP worker receives the real identity.
	c.EAP.Identity = name
	c.EAP.Password = pass
	return nil
}

type network interface {
	UDP(net.IP, uint16) (net.Conn, error)
	Dial(context.Context, net.IP, uint16) (net.Conn, error)
}

func lookup(ctx context.Context, n network, server net.IP, host string) (net.IP, error) {
	var used atomic.Bool
	resolver := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, protocol, _ string) (net.Conn, error) {
		used.Store(true)
		if protocol == "udp" || protocol == "udp4" {
			return n.UDP(server, 53)
		}
		if protocol == "tcp" || protocol == "tcp4" {
			return n.Dial(ctx, server, 53)
		}
		return nil, errors.New("unsupported DNS transport")
	}}
	ips, err := resolver.LookupIP(ctx, "ip4", host+".")
	if err != nil || !used.Load() {
		return nil, errors.New("no tunnel DNS answer")
	}
	for _, ip := range ips {
		if ip.To4() != nil && ip.IsGlobalUnicast() && !ip.IsLinkLocalUnicast() {
			return ip.To4(), nil
		}
	}
	return nil, errors.New("unusable address")
}
func resource(ctx context.Context, n network, host string, ip net.IP) (int, error) {
	tr := &http.Transport{DisableKeepAlives: true, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, ServerName: host},
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) { return n.Dial(ctx, ip, 443) }}
	defer tr.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, "HEAD", "https://"+host+"/", nil)
	if err != nil {
		return 0, err
	}
	res, err := tr.RoundTrip(req)
	if err != nil {
		return 0, errors.New("tunnel TCP/TLS or HEAD failed")
	}
	res.Body.Close()
	return res.StatusCode, nil
}
