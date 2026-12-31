package main

import (
	"context"
	"crypto/tls"
	"net"
	"time"
)

// Only an explicit user action starts this advisory check. No HTTP request,
// invitation, or game data is sent. Never gate room joins on its result.
type outboundCheck struct {
	running bool
	result  string
	dial    func(context.Context, string, string) (net.Conn, error)
}

func checkOutbound(ctx context.Context, dial func(context.Context, string, string) (net.Conn, error)) string {
	// A TLS connection rules out a TCP proxy accepting locally without a reply.
	for _, target := range []string{"www.microsoft.com:443", "www.cloudflare.com:443"} {
		if ctx.Err() != nil {
			break
		}
		attempt, cancel := context.WithTimeout(ctx, 3*time.Second)
		c, err := dial(attempt, "tcp6", target)
		cancel()
		if err == nil {
			c.Close()
			return "IPv6 出站已验证，可尝试加入。具体房间请用邀请实测。"
		}
	}
	return "未能验证 IPv6 出站，检测站也可能受限。仍可用邀请测试房主。"
}

// Called with the app lock held. Keep the desktop command loop responsive.
func (a *app) startCheck() {
	if a.outbound.running {
		return
	}
	a.outbound.running = true
	a.outbound.result = ""
	dial := a.outbound.dial
	if dial == nil {
		dial = (&tls.Dialer{}).DialContext
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		result := checkOutbound(ctx, dial)
		a.Lock()
		defer a.Unlock()
		a.outbound.running = false
		a.outbound.result = time.Now().Format("15:04:05") + "  " + result
	}()
}

func hostHint(hasAddress bool) string {
	if hasAddress {
		return "有开房候选地址 · 入站待验证"
	}
	return "暂无开房地址 · 仍可加入好友"
}

const (
	probeIdle int32 = iota
	probeDial
	probeHandshake
	probeInvite
	probeData
	probePassed
)

func (r *room) reachability() string {
	if r.remote == nil {
		if r.authenticated.Load() {
			return "本场已验证好友入站"
		}
		return "等待好友验证入站"
	}
	if r.count.Load() > 0 {
		return "已连接房主 · 游戏转发中"
	}
	stage := r.stage.Load()
	if r.probing.Load() {
		switch stage {
		case probeHandshake:
			return "已连房主 TCP · 正在握手"
		case probeInvite:
			return "正在验证房间邀请"
		case probeData:
			return "正在测试双向传输"
		default:
			return "正在连接房主 IPv6"
		}
	}
	switch stage {
	case probeDial:
		return "未连到房主 · 检查网络和房主入站"
	case probeHandshake:
		return "房主 TCP 已连通 · 握手失败"
	case probeInvite:
		return "房主 TCP 已连通 · 邀请或端口验证失败"
	case probeData:
		return "邀请已验证 · 双向测试失败"
	case probePassed:
		return "双向测试通过 · 可在游戏内加入"
	}
	return "本地已就绪 · 房主待测试"
}
