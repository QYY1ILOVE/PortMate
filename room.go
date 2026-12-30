package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"
)

type ticket struct {
	Addr        netip.AddrPort
	UDP         bool
	Pin, Secret [32]byte
}

func (t ticket) encode() string {
	addr, _ := t.Addr.MarshalBinary()
	b := append(addr, t.Pin[:]...)
	b = append(b, t.Secret[:]...)
	if t.UDP {
		b = append(b, 1)
	} else {
		b = append(b, 0)
	}
	return "PM2-" + base64.RawURLEncoding.EncodeToString(b)
}
func parse(s string, test bool) (t ticket, err error) {
	invalid := errors.New("请双方更新至 v0.3，使用完整的 PM2- 新邀请")
	if len(s) < 5 || s[:4] != "PM2-" {
		return t, invalid
	}
	b, e := base64.RawURLEncoding.DecodeString(s[4:])
	if e != nil || len(b) != 83 || b[82] > 1 || t.Addr.UnmarshalBinary(b[:18]) != nil || t.Addr.Port() < 1024 || !(global(t.Addr.Addr()) || test && t.Addr.Addr() == netip.IPv6Loopback()) {
		return t, invalid
	}
	t.UDP = b[82] == 1
	copy(t.Pin[:], b[18:50])
	copy(t.Secret[:], b[50:])
	return t, nil
}
func global(a netip.Addr) bool { return a.Is6() && a.Zone() == "" && a.As16()[0]&0xe0 == 0x20 }

type room struct {
	ln                  net.Listener
	udp                 *net.UDPConn
	info, protocol      string
	remote              *ticket
	log                 journal
	seq, sent, received atomic.Uint64
	count, failed       atomic.Int32
	probing             atomic.Bool
	mu                  sync.Mutex
	closed              bool
	sockets             map[net.Conn]bool
}

func newRoom(udp bool) *room {
	r := &room{protocol: "TCP", sockets: map[net.Conn]bool{}}
	if udp {
		r.protocol = "UDP"
	}
	return r
}
func (r *room) stop() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return
	}
	r.closed = true
	if r.ln != nil {
		r.ln.Close()
	}
	if r.udp != nil {
		r.udp.Close()
	}
	for c := range r.sockets {
		c.Close()
	}
	r.log.add("会话已关闭")
}
func (r *room) track(c net.Conn) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || len(r.sockets) >= 48 {
		c.Close()
		return false
	}
	r.sockets[c] = true
	return true
}
func (r *room) release(c net.Conn) {
	c.Close()
	r.mu.Lock()
	delete(r.sockets, c)
	r.mu.Unlock()
}
func (r *room) serve(l net.Listener, handle func(net.Conn) error) {
	r.ln = l
	go func() {
		for {
			c, e := l.Accept()
			if e != nil {
				return
			}
			if !r.track(c) {
				continue
			}
			go func() {
				defer r.release(c)
				if handle(c) != nil {
					r.failed.Add(1)
				}
			}()
		}
	}()
}
func (a *attempt) pipe(game net.Conn, wire *tls.Conn) {
	r := a.room
	game.SetDeadline(time.Time{})
	wire.SetDeadline(time.Time{})
	r.count.Add(1)
	defer r.count.Add(-1)
	a.log("转发就绪 · " + r.protocol + " · 等待游戏数据")
	type result struct {
		direction string
		n         int64
		err       error
	}
	done := make(chan result, 2)
	go func() {
		w := &meter{Writer: wire, a: a, sent: true}
		var n int64
		var e error
		if r.protocol == "UDP" {
			n, e = sendPackets(game, w)
		} else {
			n, e = io.Copy(w, game)
		}
		done <- result{"本机 → 对端", n, e}
	}()
	go func() {
		w := &meter{Writer: game, a: a}
		var n int64
		var e error
		if r.protocol == "UDP" {
			n, e = readPackets(wire, w)
		} else {
			n, e = io.Copy(w, wire)
		}
		done <- result{"对端 → 本机", n, e}
	}()
	x := <-done
	game.Close()
	wire.NetConn().Close()
	y := <-done
	a.log(fmt.Sprintf("结束 · %s %d B · %s %d B · 首先结束的方向 %s，%s", x.direction, x.n, y.direction, y.n, x.direction, reason(x.err)))
}
func host(ip netip.Addr, target string, owned func() bool) (*room, error) {
	return hostGame(ip, target, owned, false)
}
func hostGame(ip netip.Addr, target string, owned func() bool, udp bool) (*room, error) {
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		return nil, e
	}
	now := time.Now()
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: now.Add(-time.Minute), NotAfter: now.Add(24 * time.Hour), KeyUsage: x509.KeyUsageDigitalSignature}
	der, e := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if e != nil {
		return nil, e
	}
	cfg := &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, SessionTicketsDisabled: true}
	l, e := net.Listen("tcp6", netip.AddrPortFrom(ip, 0).String())
	if e != nil {
		return nil, e
	}
	t := ticket{Addr: l.Addr().(*net.TCPAddr).AddrPort(), Pin: sha256.Sum256(der)}
	rand.Read(t.Secret[:])

	t.UDP = udp
	r := newRoom(udp)
	r.info = t.encode()
	_, p, _ := net.SplitHostPort(target)
	r.log.add(fmt.Sprintf("房主 · IPv6 TCP %d 监听中 → 本机 %s %s · 等待好友测试", t.Addr.Port(), r.protocol, p))
	r.serve(l, func(c net.Conn) error {
		a := r.trace("收到 IPv6 TCP 连接 · 开始 TLS 握手")
		c.SetDeadline(time.Now().Add(15 * time.Second))
		raw := &handshakeConn{Conn: c}
		wire := tls.Server(raw, cfg)
		err := wire.Handshake()
		a.handshakeStats(raw)
		if err != nil {
			return a.failure("TLS 握手", err)
		}
		a.log("TLS 1.3 握手成功 · 等待邀请验证")
		c.SetDeadline(time.Now().Add(10 * time.Second))
		var proof [33]byte
		if _, err := io.ReadFull(wire, proof[:]); err != nil {
			return a.failure("接收邀请凭证", err)
		}
		if subtle.ConstantTimeCompare(t.Secret[:], proof[:32]) != 1 || proof[32] > 1 {
			wire.Write([]byte{2})
			return a.failure("邀请无效", nil)
		}
		if !owned() {
			wire.Write([]byte{3})
			return a.failure("游戏端口归属已改变", nil)
		}
		a.log("邀请与本机端口归属验证通过")
		if proof[32] == 1 {
			if _, err := wire.Write([]byte{1}); err != nil {
				return a.failure("答复测试", err)
			}
			var block [4096]byte
			if _, err := io.ReadFull(wire, block[:]); err != nil {
				return a.failure("接收测试数据", err)
			}
			if _, err := wire.Write(block[:]); err != nil {
				return a.failure("返回测试数据", err)
			}
			a.log("连通测试 · 已回送 4096 B · 未连接游戏")
			return nil
		}
		a.log("准备转发到本机 " + r.protocol + " " + p)
		game, err := net.DialTimeout(map[bool]string{true: "udp4", false: "tcp4"}[udp], target, 3*time.Second)
		if err != nil {
			wire.Write([]byte{4})
			return a.failure("连接游戏端口", err)
		}
		defer game.Close()
		if _, err = wire.Write([]byte{1}); err != nil {
			return a.failure("通知客机", err)
		}
		a.pipe(game, wire)
		return nil
	})
	return r, nil
}

func (r *room) connect(game net.Conn) error {
	t := r.remote
	probe := game == nil
	label := "本机游戏已发起连接"
	if probe {
		label = "连通测试"
	}
	a := r.trace(label + " · 正在连接房主 IPv6 TCP")
	peer, e := net.DialTimeout("tcp6", t.Addr.String(), 8*time.Second)
	if e != nil {
		return a.failure("IPv6 TCP 连接，检查邀请、入站规则及双方 IPv6", e)
	}
	if !r.track(peer) {
		return a.failure("会话已结束或连接数已满", nil)
	}
	defer r.release(peer)
	a.log("TCP 已连接 · 开始 TLS 握手")
	cfg := &tls.Config{MinVersion: tls.VersionTLS13,
		// Authenticate the exact certificate in the invitation instead of a public CA.
		InsecureSkipVerify: true, VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) != 1 || sha256.Sum256(cs.PeerCertificates[0].Raw) != t.Pin {
				return errPin
			}
			return nil
		}}

	peer.SetDeadline(time.Now().Add(15 * time.Second))
	raw := &handshakeConn{Conn: peer}
	wire := tls.Client(raw, cfg)
	e = wire.Handshake()
	a.handshakeStats(raw)
	if e != nil {
		return a.failure("TLS 握手或证书验证", e)
	}
	a.log("TLS 1.3 与房主指纹验证通过 · 发送邀请凭证")
	peer.SetDeadline(time.Now().Add(10 * time.Second))
	proof := append(t.Secret[:], byte(0))
	if probe {
		proof[32] = 1
	}
	if _, e = wire.Write(proof); e != nil {
		return a.failure("发送邀请凭证", e)
	}
	var ok [1]byte
	if _, e = io.ReadFull(wire, ok[:]); e != nil {
		return a.failure("等待房主认证回复", e)
	}
	switch ok[0] {
	case 1:
		a.log("房主已确认邀请")
	case 2:
		return a.failure("邀请无效，请重新复制", nil)
	case 3:
		return a.failure("房主游戏端口已改变", nil)
	case 4:
		return a.failure("房主无法连接游戏端口", nil)
	default:
		return a.failure("不兼容的响应", nil)
	}
	if probe {
		var sent, back [4096]byte
		rand.Read(sent[:])
		if _, e = wire.Write(sent[:]); e != nil {
			return a.failure("发送测试数据", e)
		}
		if _, e = io.ReadFull(wire, back[:]); e != nil || !bytes.Equal(sent[:], back[:]) {
			return a.failure("4096 B 回传校验", e)
		}
		a.log("连通测试通过 · 双向 4096 B · 请在游戏内加入")
		return nil
	}
	a.pipe(game, wire)
	return nil
}
func (r *room) probe() {
	if r.remote == nil || !r.probing.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer r.probing.Store(false)
		if r.connect(nil) != nil {
			r.failed.Add(1)
		}
	}()
}
func join(t ticket, local string) (*room, error) {
	r := newRoom(t.UDP)
	r.remote = &t
	if t.UDP {
		if e := r.startUDP(local); e != nil {
			return nil, e
		}
	} else {
		l, e := net.Listen("tcp4", local)
		if e != nil {
			return nil, e
		}
		r.info = l.Addr().String()
		r.serve(l, func(c net.Conn) error {
			if !sameMachine(c.RemoteAddr().(*net.TCPAddr).AddrPort().Addr(), c.LocalAddr().(*net.TCPAddr).AddrPort().Addr()) {
				return nil
			}
			return r.connect(c)
		})
	}
	_, port, _ := net.SplitHostPort(r.info)
	r.log.add("客机 · 本机 " + r.protocol + " " + port + " 已就绪 · 等待游戏连接")
	return r, nil
}
