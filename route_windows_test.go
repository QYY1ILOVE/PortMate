package main

import (
	"context"
	"net"
	"net/netip"
	"strings"
	"syscall"
	"testing"
	"time"
)

func loopAdapter(t *testing.T) adapter {
	list, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	for _, nic := range list {
		if nic.Flags&net.FlagLoopback != 0 {
			return adapter{nic.Index, nic.Name}
		}
	}
	t.Fatal("no loopback")
	return adapter{}
}
func TestPinnedLoopback(t *testing.T) {
	route := loopAdapter(t)
	l, err := route.listen("[::1]:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	c, err := route.dial(ctx, "tcp6", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	server, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	for _, conn := range []net.Conn{c, server} {
		raw, err := conn.(*net.TCPConn).SyscallConn()
		if err != nil {
			t.Fatal(err)
		}
		var got int
		var optErr error
		if err = raw.Control(func(fd uintptr) {
			got, optErr = syscall.GetsockoptInt(syscall.Handle(fd), syscall.IPPROTO_IPV6, ipv6UnicastIF)
		}); err != nil || optErr != nil || got != route.Index {
			t.Fatal("pinned socket", got, err, optErr)
		}
	}
	h, err := openRoomOn(route, netip.IPv6Loopback(), "127.0.0.1:7777", func() bool { return true }, false, false)
	if err != nil {
		t.Fatal(err)
	}
	defer h.stop()
	tk, err := parse(h.info, true)
	if err != nil {
		t.Fatal(err)
	}
	j, err := joinOn(route, tk, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer j.stop()
	if err = j.connect(nil); err != nil {
		t.Fatal(err)
	}
}
func TestInvalidSelection(t *testing.T) {
	a := new(app)
	if _, err := a.run(request{Op: "select", Route: -1}); err == nil {
		t.Fatal("unknown accepted")
	}
	a.outbound.route = adapter{1, "missing-interface"}
	if _, err := a.run(request{Op: "ipv6check"}); err == nil {
		t.Fatal("silently fell back")
	}
	if _, err := a.run(request{Op: "join"}); err == nil || err.Error() != errAdapter.Error() {
		t.Fatal(err)
	}
	a.outbound.result = "正常"
	a.outbound.completed = time.Now()
	res, err := a.run(request{Op: "select"})
	if err != nil || res["outbound"] != "未检测" || res["route"] != 0 {
		t.Fatal("stale")
	}
	a.active = newRoom(false)
	if _, err = a.run(request{Op: "select"}); err == nil {
		t.Fatal("changed live route")
	}
	a.close()
}
func TestSelectAdapter(t *testing.T) {
	a := new(app)
	choices := adapters()
	if len(choices) < 2 {
		t.Skip("no active adapter")
	}
	n := choices[1]
	a.outbound.result = "正常"
	a.outbound.completed = time.Now()
	res, err := a.run(request{Op: "select", Route: n.Index})
	if err != nil || res["route"] != n.Index || res["outbound"] != "未检测" {
		t.Fatal("select", err)
	}
	_, labels := n.addresses()
	for _, label := range labels {
		if !strings.HasPrefix(label, n.Name+" · ") {
			t.Fatal("cross-adapter address")
		}
	}
	tk := ticket{Addr: netip.MustParseAddrPort("[2001:db8::1]:7777")}
	if _, err = a.run(request{Op: "join", Invite: tk.encode()}); err != nil {
		t.Fatal(err)
	}
	defer a.close()
	if a.active.route != n {
		t.Fatal("guest not pinned")
	}
}
