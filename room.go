package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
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
	Pin, Secret [32]byte
}

func (t ticket) encode() string {
	addr, _ := t.Addr.MarshalBinary()
	b := append(addr, t.Pin[:]...)
	return "PM1-" + base64.RawURLEncoding.EncodeToString(append(b, t.Secret[:]...))
}
func parse(s string, test bool) (t ticket, err error) {
	invalid := errors.New("邀请格式或 IPv6 地址无效，请复制完整邀请")
	if len(s) < 5 || s[:4] != "PM1-" {
		return t, invalid
	}
	b, e := base64.RawURLEncoding.DecodeString(s[4:])
	if e != nil || len(b) != 82 || t.Addr.UnmarshalBinary(b[:18]) != nil || t.Addr.Port() < 1024 || !(global(t.Addr.Addr()) || test && t.Addr.Addr() == netip.IPv6Loopback()) {
		return t, invalid
	}
	copy(t.Pin[:], b[18:50])
	copy(t.Secret[:], b[50:])
	return t, nil
}
func global(a netip.Addr) bool { return a.Is6() && a.Zone() == "" && a.As16()[0]&0xe0 == 0x20 }

type room struct {
	ln      net.Listener
	info    string
	count   atomic.Int32
	failed  atomic.Int32
	mu      sync.Mutex
	closed  bool
	sockets map[net.Conn]bool
}

func (r *room) stop() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
	r.ln.Close()
	for c := range r.sockets {
		c.Close()
	}
}
func (r *room) serve(l net.Listener, handle func(net.Conn) error) {
	r.ln = l
	r.sockets = map[net.Conn]bool{}
	go func() {
		for {
			c, e := l.Accept()
			if e != nil {
				return
			}
			r.mu.Lock()
			if r.closed || len(r.sockets) >= 24 {
				r.mu.Unlock()
				c.Close()
				continue
			}
			r.sockets[c] = true
			r.mu.Unlock()
			go func() {
				defer func() { c.Close(); r.mu.Lock(); delete(r.sockets, c); r.mu.Unlock() }()
				c.SetDeadline(time.Now().Add(9 * time.Second))
				if handle(c) != nil {
					r.failed.Add(1)
				}
			}()
		}
	}()
}
func (r *room) pipe(a, b net.Conn) {
	a.SetDeadline(time.Time{})
	b.SetDeadline(time.Time{})
	r.count.Add(1)
	defer r.count.Add(-1)
	done := make(chan struct{}, 1)
	transfer := func(dst, src net.Conn) { io.Copy(dst, src); done <- struct{}{} }
	go transfer(a, b)
	go transfer(b, a)
	<-done
	a.Close()
	b.Close()
	<-done
}
func host(ip netip.Addr, target string, owned func() bool) (*room, error) {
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
	r := &room{info: t.encode()}
	r.serve(l, func(c net.Conn) error {
		wire := tls.Server(c, cfg)
		var proof [32]byte
		if _, err := io.ReadFull(wire, proof[:]); err != nil {
			return err
		}
		if subtle.ConstantTimeCompare(t.Secret[:], proof[:]) != 1 || !owned() {
			return errors.New("拒绝连接")
		}
		game, err := net.DialTimeout("tcp4", target, 3*time.Second)
		if err != nil {
			return err
		}
		defer game.Close()
		if _, err = wire.Write([]byte{1}); err != nil {
			return err
		}
		r.pipe(cWithTLS{wire, c}, game)
		return nil
	})
	return r, nil
}

// Close the underlying connection immediately even when the peer is stalled.
type cWithTLS struct {
	*tls.Conn
	raw net.Conn
}

func (c cWithTLS) Close() error { return c.raw.Close() }

func join(t ticket, local string) (*room, error) {
	cfg := &tls.Config{MinVersion: tls.VersionTLS13,
		// Authenticate the exact certificate in the invitation instead of a public CA.
		InsecureSkipVerify: true, VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) != 1 || sha256.Sum256(cs.PeerCertificates[0].Raw) != t.Pin {
				return errors.New("房主身份不符")
			}
			return nil
		}}
	l, e := net.Listen("tcp4", local)
	if e != nil {
		return nil, e
	}
	r := &room{info: l.Addr().String()}
	r.serve(l, func(c net.Conn) error {
		peer, e := net.DialTimeout("tcp6", t.Addr.String(), 5*time.Second)
		if e != nil {
			return e
		}
		defer peer.Close()
		peer.SetDeadline(time.Now().Add(6 * time.Second))
		wire := tls.Client(peer, cfg)
		if _, e = wire.Write(t.Secret[:]); e != nil {
			return e
		}
		var ok [1]byte
		if _, e = io.ReadFull(wire, ok[:]); e != nil || ok[0] != 1 {
			return errors.New("认证失败")
		}
		r.pipe(c, cWithTLS{wire, peer})
		return nil
	})
	return r, nil
}
