package main

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/netip"
	"sync"
	"time"
)

// One authenticated TLS stream per local sender. Framing preserves datagrams,
// but a lost network segment can delay later packets (TCP head-of-line blocking).
const maxDatagram = 65507

func sendPackets(game net.Conn, wire io.Writer) (total int64, err error) {
	b := make([]byte, maxDatagram+2)
	for {
		game.SetReadDeadline(time.Now().Add(90 * time.Second))
		n, e := game.Read(b[2:])
		if e != nil {
			return total, e
		}
		if n == 0 {
			continue
		}
		binary.BigEndian.PutUint16(b, uint16(n))
		if _, e = wire.Write(b[:n+2]); e != nil {
			return total, e
		}
		total += int64(n)
	}
}
func readPackets(wire io.Reader, game io.Writer) (total int64, err error) {
	b := make([]byte, maxDatagram)
	for {
		if _, e := io.ReadFull(wire, b[:2]); e != nil {
			return total, e
		}
		n := int(binary.BigEndian.Uint16(b))
		if n == 0 || n > maxDatagram {
			return total, errors.New("invalid datagram")
		}
		if _, e := io.ReadFull(wire, b[:n]); e != nil {
			return total, e
		}
		if _, e := game.Write(b[:n]); e != nil {
			return total, e
		}
		total += int64(n)
	}
}
func (r *room) startUDP(local string) error {
	addr, e := net.ResolveUDPAddr("udp4", local)
	if e != nil {
		return e
	}
	sock, e := net.ListenUDP("udp4", addr)
	if e != nil {
		return e
	}
	r.udp = sock
	r.info = sock.LocalAddr().String()
	var mu sync.Mutex
	peers := map[netip.AddrPort]net.Conn{}
	go func() {
		defer func() {
			mu.Lock()
			defer mu.Unlock()
			for _, c := range peers {
				c.Close()
			}
		}()
		buf := make([]byte, maxDatagram)
		for {
			n, src, e := sock.ReadFromUDPAddrPort(buf)
			if e != nil {
				return
			}
			if n == 0 || !sameMachine(src.Addr(), addr.AddrPort().Addr()) {
				continue
			}
			mu.Lock()
			link := peers[src]
			if link == nil && len(peers) < 12 {
				var game net.Conn
				link, game = net.Pipe()
				peers[src] = link
				go func() {
					defer game.Close()
					if r.connect(game) != nil {
						r.failed.Add(1)
					}
				}()
				go func() {
					defer func() { link.Close(); mu.Lock(); delete(peers, src); mu.Unlock() }()
					reply := make([]byte, maxDatagram)
					for {
						m, e := link.Read(reply)
						if e != nil {
							return
						}
						if _, e = sock.WriteToUDPAddrPort(reply[:m], src); e != nil {
							return
						}
					}
				}()
			}
			mu.Unlock()
			if link != nil {
				link.SetWriteDeadline(time.Now().Add(35 * time.Second))
				if _, e := link.Write(buf[:n]); e != nil {
					link.Close()
				}
			}
		}
	}()
	return nil
}
