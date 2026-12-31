package main

import (
	"context"
	"net"
	"slices"
	"time"
)

// Only an explicit user action starts this advisory check. No HTTP request,
// invitation, or game data is sent. Never gate room joins on its result.
type outboundCheck struct {
	route     adapter
	running   bool
	ips       []string
	result    string
	completed time.Time
	dial      func(context.Context, string, string) (net.Conn, error)
}

func checkOutbound(ctx context.Context, dial func(context.Context, string, string) (net.Conn, error)) bool {
	// Fixed numeric endpoints avoid DNS and never accept a caller-supplied test target.
	// TCP success alone is advisory: a tunnel can accept locally.
	for _, target := range []string{"[2400:3200::1]:443", "[2606:4700:4700::1111]:443"} {
		if ctx.Err() != nil {
			break
		}
		attempt, cancel := context.WithTimeout(ctx, 3*time.Second)
		c, err := dial(attempt, "tcp6", target)
		cancel()
		if err == nil {
			c.Close()
			return true
		}
	}
	return false
}

// Called with the app lock held. Keep the desktop command loop responsive.
func (a *app) startCheck() {
	if a.outbound.running {
		return
	}
	a.outbound.running = true
	a.outbound.result = ""
	a.outbound.completed = time.Time{}
	before := a.outbound.ips
	dial := a.outbound.dial
	if dial == nil {
		dial = a.outbound.route.dial
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		result := checkOutbound(ctx, dial)
		a.Lock()
		defer a.Unlock()
		a.outbound.running = false
		a.outbound.refresh()
		if !slices.Equal(before, a.outbound.ips) {
			return
		}
		a.outbound.completed = time.Now()
		a.outbound.result = "未连通"
		if result {
			a.outbound.result = "正常"
		}
	}()
}

func (o *outboundCheck) refresh() {
	ips, _ := o.route.addresses()
	o.setAddresses(ips)
}
func (o *outboundCheck) setAddresses(ips []string) {
	if !slices.Equal(o.ips, ips) {
		o.result = ""
		o.completed = time.Time{}
	}
	o.ips = ips
}
func (o *outboundCheck) summary(res map[string]any) {
	has := len(o.ips) > 0
	res["route"] = o.route.Index
	res["publicIPv6"] = has
	res["checking"] = o.running
	state := o.result
	if o.running {
		state = "检测中…"
	} else if state == "" || time.Since(o.completed) > time.Minute {
		state = "未检测"
	}
	res["outbound"] = state
	res["advice"] = advice(has, state)
}
func advice(has bool, state string) string {
	switch state {
	case "正常":
		if has {
			return "可以尝试开房或加入，开房后请好友验证入站。"
		}
		return "建议作为客机，粘贴好友邀请测试连接。"
	case "未连通":
		if has {
			return "可尝试开房，请好友验证入站，加入前建议换网重测。"
		}
		return "建议切换网络或使用手机热点，仍可直接测试邀请。"
	case "检测中…":
		return "正在尝试连接公共节点，请稍候。"
	}
	if has {
		return "可以尝试开房，有邀请也可直接测试。"
	}
	return "暂无开房地址，仍可用好友邀请直接测试。"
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
		if r.tryOtherIPv6.Load() {
			return "握手超时 · 可换个 IPv6 重开房间"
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
