// Package stack provides an isolated IPv4 stack with no native network fallback.
package stack

import (
	"context"
	"gvisor.dev/gvisor/pkg/buffer"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/link/channel"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	s "gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/udp"
	"net"
)

type Stack struct {
	net *s.Stack
	ep  *channel.Endpoint
}

func New(ip net.IP) *Stack {
	n := s.New(s.Options{NetworkProtocols: []s.NetworkProtocolFactory{ipv4.NewProtocol}, TransportProtocols: []s.TransportProtocolFactory{tcp.NewProtocol, udp.NewProtocol}})
	ep := channel.New(256, 1280, "")
	if err := n.CreateNIC(1, ep); err != nil {
		panic(err.String())
	}
	if err := n.AddProtocolAddress(1, tcpip.ProtocolAddress{Protocol: ipv4.ProtocolNumber, AddressWithPrefix: tcpip.AddrFromSlice(ip.To4()).WithPrefix()}, s.AddressProperties{}); err != nil {
		panic(err.String())
	}
	n.AddRoute(tcpip.Route{Destination: header.IPv4EmptySubnet, NIC: 1})
	return &Stack{n, ep}
}
func (n *Stack) Close() { n.net.Close(); n.ep.Close() }
func (n *Stack) Input(b []byte) {
	pkt := s.NewPacketBuffer(s.PacketBufferOptions{Payload: buffer.MakeWithData(b)})
	defer pkt.DecRef()
	n.ep.InjectInbound(ipv4.ProtocolNumber, pkt)
}
func (n *Stack) Output(ctx context.Context, send func([]byte) error) {
	for {
		p := n.ep.ReadContext(ctx)
		if p == nil {
			return
		}
		v := p.ToView()
		p.DecRef()
		err := send(v.AsSlice())
		v.Release()
		if err != nil {
			return
		}
	}
}
func dest(ip net.IP, port uint16) tcpip.FullAddress {
	return tcpip.FullAddress{NIC: 1, Addr: tcpip.AddrFromSlice(ip.To4()), Port: port}
}
func (n *Stack) Dial(ctx context.Context, ip net.IP, port uint16) (net.Conn, error) {
	return gonet.DialContextTCP(ctx, n.net, dest(ip, port), ipv4.ProtocolNumber)
}
func (n *Stack) Listen(ip net.IP, port uint16) (net.Listener, error) {
	return gonet.ListenTCP(n.net, dest(ip, port), ipv4.ProtocolNumber)
}
func (n *Stack) UDP(ip net.IP, port uint16) (net.Conn, error) {
	a := dest(ip, port)
	return gonet.DialUDP(n.net, nil, &a, ipv4.ProtocolNumber)
}
