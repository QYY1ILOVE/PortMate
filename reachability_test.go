package main

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestOptionalIPv6Check(t *testing.T) {
	calls := 0
	dial := func(ctx context.Context, network, addr string) (net.Conn, error) {
		calls++
		if _, ok := ctx.Deadline(); !ok || network != "tcp6" || !strings.HasSuffix(addr, ":443") || !netip.MustParseAddrPort(addr).Addr().Is6() {
			t.Fatal("unbounded or non-v6 probe")
		}
		if calls != 2 {
			return nil, errors.New("private address hidden")
		}
		a, b := net.Pipe()
		b.Close()
		return a, nil
	}
	if !checkOutbound(context.Background(), dial) || calls != 2 {
		t.Fatal("fallback")
	}
	if checkOutbound(context.Background(), dial) {
		t.Fatal("unexpected success")
	}
	if !strings.Contains(hostHint(false), "仍可加入") || !strings.Contains(hostHint(true), "待验证") {
		t.Fatal("role conflation")
	}
}
func TestCheckDoesNotBlockGuest(t *testing.T) {
	a := new(app)
	wait := make(chan struct{})
	a.outbound.dial = func(ctx context.Context, _, _ string) (net.Conn, error) {
		select {
		case <-wait:
		case <-ctx.Done():
		}
		return nil, errors.New("test site unavailable")
	}
	res, err := a.run(request{Op: "ipv6check"})
	if err != nil || res["checking"] != true {
		t.Fatal("check not running")
	}
	// Documentation address used only to create a local guest listener; no dial.
	tk := ticket{Addr: netip.MustParseAddrPort("[2001:db8::1]:7777")}
	res, err = a.run(request{Op: "join", Invite: tk.encode()})
	close(wait)
	if err != nil || res["mode"] != "join" {
		t.Fatal("check gated guest", err)
	}
	defer a.run(request{Op: "stop"})
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		res, _ = a.run(request{Op: "status"})
		if res["checking"] == false && res["outbound"] == "未连通" {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("result missing")
}
func TestRoomReachability(t *testing.T) {
	h, err := host(netip.IPv6Loopback(), "127.0.0.1:7777", func() bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	defer h.stop()
	tk, err := parse(h.info, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []bool{true, false} {
		candidate := tk
		if bad {
			candidate.Secret[0] ^= 1
		}
		j, err := join(candidate, "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer j.stop()
		j.probe()
		deadline := time.Now().Add(4 * time.Second)
		for j.probing.Load() && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		if bad {
			if !strings.Contains(j.reachability(), "邀请或端口验证失败") || h.authenticated.Load() {
				t.Fatal("false positive", j.reachability())
			}
		} else if !strings.Contains(j.reachability(), "双向测试通过") || !strings.Contains(h.reachability(), "已验证") || j.count.Load() != 0 {
			t.Fatal(j.reachability())
		}
	}
}

func TestRecommendations(t *testing.T) {
	for _, tc := range []struct {
		has         bool
		state, want string
	}{
		{true, "正常", "开房或加入"}, {false, "正常", "建议作为客机"},
		{true, "未连通", "请好友验证入站"}, {false, "未连通", "切换网络"},
	} {
		o := outboundCheck{result: tc.state, completed: time.Now()}
		if tc.has {
			o.ips = []string{"2001:db8::1"}
		}
		res := map[string]any{}
		o.summary(res)
		if res["publicIPv6"] != tc.has || res["outbound"] != tc.state || !strings.Contains(res["advice"].(string), tc.want) {
			t.Fatal(res)
		}
		o.setAddresses([]string{"2001:db8::2"})
		o.summary(res)
		if res["outbound"] != "未检测" {
			t.Fatal("stale result")
		}
	}
}
