// Package profile builds a credential-free student VPN profile for offline checks.
package profile

import (
	"github.com/wsm25/swan"
	"io"
	"net"
)

const Gateway = "stu.vpn.sjtu.edu.cn"
const Radius = "radius.net.sjtu.edu.cn"

// The SII Link L3 adapter needs this packet interface.
var _ io.ReadWriteCloser = (*swan.Tunnel)(nil)

func Student(ip net.IP) (swan.Config, error) {
	c := swan.DefaultConfig(ip)
	c.RightID = "@" + Gateway
	c.AAAIdentity = "@" + Radius
	// Candidate for local parser tests only. Network compatibility is unverified.
	var err error
	c.IKEProposals, c.ESPProposals, err = swan.ParseStrongswanProposals("aes256gcm16-prfsha512-curve25519", "aes256gcm16-prfsha512-curve25519")
	return c, err
}
