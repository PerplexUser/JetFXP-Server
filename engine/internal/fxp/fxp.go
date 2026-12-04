package fxp

import (
	"errors"
	"jetfxp/server/internal/config"
	"net"
	"net/netip"
	"strings"
)

var ErrDenied = errors.New("data peer is not permitted")

func Allowed(c config.Config, u config.User, control, peer netip.Addr, port int, active, tls bool, own []netip.Addr) error {
	control = control.Unmap()
	peer = peer.Unmap()
	if active && port < 1024 {
		return ErrDenied
	}
	if peer == control {
		return nil
	}
	if tls || !c.Fxp.Enabled || u.Guest || !peer.Is4() || !control.Is4() {
		return ErrDenied
	}
	enabled := u.Fxp
	for _, g := range c.Groups {
		if g.ID == u.GroupID && g.Fxp {
			enabled = true
		}
	}
	if !enabled {
		return ErrDenied
	}
	if !peer.IsGlobalUnicast() || peer.IsLoopback() || peer.IsLinkLocalUnicast() || peer.IsUnspecified() {
		return ErrDenied
	}
	a := peer.As4()
	if a[3] == 255 || a[3] == 0 || a[0] == 0 || a[0] >= 224 {
		return ErrDenied
	}
	for _, ip := range own {
		if ip.Unmap() == peer {
			return ErrDenied
		}
	}
	for _, x := range []string{"169.254.0.0/16", "100.100.100.200/32", "192.0.0.0/24", "198.18.0.0/15"} {
		p := netip.MustParsePrefix(x)
		if p.Contains(peer) {
			return ErrDenied
		}
	}
	direction := "Passive"
	if active {
		direction = "Active"
	}
	for _, r := range c.Fxp.Peers {
		p, e := netip.ParsePrefix(r.CIDR)
		if e == nil && p.Bits() > 0 && r.Direction == direction && p.Contains(peer) && (!active || port >= r.Ports.First && port <= r.Ports.Last) {
			return nil
		}
	}
	return ErrDenied
}
func OwnIPs() []netip.Addr {
	out := []netip.Addr{}
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		ip, e := netip.ParseAddr(strings.Split(a.String(), "/")[0])
		if e == nil {
			out = append(out, ip.Unmap())
		}
	}
	return out
}
