package main

import (
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestAlternativeIPv6Hint(t *testing.T) {
	ip := netip.MustParseAddr("2001:db8::1")
	addr := func(s string) net.Addr {
		return &net.IPNet{IP: net.ParseIP(s), Mask: net.CIDRMask(64, 128)}
	}
	current, other := addr(ip.String()), addr("2001:db8::2")
	if !hasAlternative(ip, []net.Addr{other, current}) ||
		hasAlternative(ip, []net.Addr{current, current, addr("fe80::1")}) ||
		hasAlternative(ip, []net.Addr{other, addr("2001:db8::3")}) {
		t.Fatal("expected a distinct public address on the same adapter")
	}
	r := newRoom(false)
	defer r.stop()
	r.trace("test").hostHandshakeFailure(net.ErrClosed, ip)
	if strings.Contains(r.reachability(), "重开") {
		t.Fatal("unexpected suggestion before timeout")
	}
	r.tryOtherIPv6.Store(true)
	if !strings.Contains(r.reachability(), "重开") {
		t.Fatal("missing hint")
	}
	r.authenticated.Store(true)
	if strings.Contains(r.reachability(), "重开") {
		t.Fatal("stale hint after success")
	}
}

func TestProbeAndLogs(t *testing.T) {
	game, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer game.Close()
	h, e := host(netip.IPv6Loopback(), game.Addr().String(), func() bool { return true })
	if e != nil {
		t.Fatal(e)
	}
	defer h.stop()
	ticket, e := parse(h.info, true)
	if e != nil {
		t.Fatal(e)
	}
	j, e := join(ticket, "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer j.stop()
	if err := j.connect(nil); err != nil {
		t.Fatal(err)
	}
	if j.count.Load() != 0 || h.count.Load() != 0 || !strings.Contains(j.log.text(), "测试通过") {
		t.Fatal(j.log.text())
	}
	game.(*net.TCPListener).SetDeadline(time.Now().Add(100 * time.Millisecond))
	if s, e := game.Accept(); e == nil {
		s.Close()
		t.Fatal("probe reached game")
	}
	if strings.Contains(j.log.text()+h.log.text(), "PM4-") || strings.Contains(h.log.text(), "::1") {
		t.Fatal("credential/address leak")
	}
	ticket.Secret[0] ^= 2
	bad, e := join(ticket, "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer bad.stop()
	if bad.connect(nil) == nil || !strings.Contains(bad.log.text(), "邀请无效") {
		t.Fatal(bad.log.text())
	}
	var log journal
	for i := 0; i < 500; i++ {
		log.add("test")
	}
	if len(log.rows) != 180 {
		t.Fatal("unbounded log")
	}
}
func TestHandshakeTimeout(t *testing.T) {
	l, e := net.Listen("tcp6", "[::1]:0")
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	j, e := join(ticket{Addr: l.Addr().(*net.TCPAddr).AddrPort()}, "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer j.stop()
	go func() {
		c, e := l.Accept()
		if e == nil {
			defer c.Close()
			time.Sleep(16 * time.Second)
		}
	}()
	if j.connect(nil) == nil || !strings.Contains(j.log.text(), "TLS 握手或证书验证 · 等待超时") {
		t.Fatal(j.log.text())
	}
	t.Log(j.log.text())
}
func TestUDP(t *testing.T)      { testUDPMode(t, false) }
func TestPlainUDP(t *testing.T) { testUDPMode(t, true) }
func testUDPMode(t *testing.T, plain bool) {
	game, e := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if e != nil {
		t.Fatal(e)
	}
	defer game.Close()
	h, e := openRoom(netip.IPv6Loopback(), game.LocalAddr().String(), func() bool { return true }, true, plain)
	if e != nil {
		t.Fatal(e)
	}
	defer h.stop()
	tk, e := parse(h.info, true)
	if e != nil || !tk.UDP {
		t.Fatal("UDP invitation")
	}
	j, e := join(tk, "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer j.stop()
	players := []net.Conn{}
	game.SetDeadline(time.Now().Add(4 * time.Second))
	for i := 0; i < 2; i++ {
		p, e := net.Dial("udp4", j.info)
		if e != nil {
			t.Fatal(e)
		}
		defer p.Close()
		p.SetDeadline(time.Now().Add(4 * time.Second))
		players = append(players, p)
	}
	buf := make([]byte, 65535)
	sources := map[string]bool{}
	for _, size := range []int{1, 1200, 8192, 50000} {
		for i, p := range players {
			msg := strings.Repeat(string(rune(65+i)), size)
			if _, e = p.Write([]byte(msg)); e != nil {
				t.Fatal(e)
			}
			n, addr, e := game.ReadFromUDP(buf)
			if e != nil || string(buf[:n]) != msg {
				t.Fatal("up", n, e, j.log.text(), h.log.text())
			}
			sources[addr.String()] = true
			game.WriteToUDP(buf[:n], addr)
			n, e = p.Read(buf)
			if e != nil || string(buf[:n]) != msg {
				t.Fatal("down", n, e)
			}
		}
	}
	if len(sources) != 2 {
		t.Fatal("unexpected peer reuse")
	}
}
func TestMayday(t *testing.T) {
	p := endpoint{Name: "MaydayAirways.exe", Port: 7777, Proto: "UDP", Address: "0.0.0.0"}
	p.classify()
	if !p.Allowed || p.Hint == "" {
		t.Fatal(p)
	}
	other := endpoint{Name: p.Name, Port: 47584, Proto: "TCP", Address: p.Address}
	other.classify()
	if other.Allowed {
		t.Fatal(other)
	}
}
func TestLocalOnlyBindings(t *testing.T) {
	local := netip.MustParseAddr("192.168.1.2")
	if sameMachine(netip.MustParseAddr("192.168.1.3"), local) || !sameMachine(local, local) {
		t.Fatal("sender filter")
	}
	if _, err := parse("PM1-wrong", false); err == nil {
		t.Fatal("old invite")
	}
	p := endpoint{Name: "TerrariaServer.exe", Proto: "UDP", Port: 7777, Address: "0.0.0.0"}
	p.classify()
	if p.Allowed {
		t.Fatal("terraria UDP")
	}
}
func TestStatusFlow(t *testing.T) {
	h, err := host(netip.IPv6Loopback(), "127.0.0.1:7777", func() bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	defer h.stop()
	ticket, err := parse(h.info, true)
	if err != nil {
		t.Fatal(err)
	}
	j, err := join(ticket, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	a := app{mode: "join", active: j}
	defer a.close()
	if _, e := a.run(request{Op: "probe"}); e != nil {
		t.Fatal(e)
	}
	deadline := time.Now().Add(4 * time.Second)
	for j.probing.Load() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	res, e := a.run(request{Op: "stop"})
	if e != nil {
		t.Fatal(e)
	}
	log := res["log"].(string)
	if !strings.Contains(log, "测试通过") || !strings.Contains(log, "已关闭") || strings.Contains(log, h.info) {
		t.Fatal(log)
	}
}
