package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"
	"net"
)

// Explicitly selected plaintext transport. Never negotiates down from TLS.
// Each direction has its own record key bound to both fresh challenges.
// First authenticated records carry the operation and the host's answer.
type signedStream struct {
	net.Conn
	tx, rx     []byte
	send, recv uint64
	pending    []byte
}

func mac(key []byte, parts ...[]byte) []byte {
	h := hmac.New(sha256.New, key)
	for _, p := range parts {
		h.Write(p)
	}
	return h.Sum(nil)
}

func beginCompat(c net.Conn, t ticket, host bool) (*signedStream, error) {
	var mine, other [32]byte
	rand.Read(mine[:])
	// Guest sends first. Never send the invitation or a reusable credential.
	if !host {
		if _, err := c.Write(mine[:]); err != nil {
			return nil, err
		}
	}
	if _, err := io.ReadFull(c, other[:]); err != nil {
		return nil, err
	}
	if host {
		if _, err := c.Write(mine[:]); err != nil {
			return nil, err
		}
	}
	guest, server := mine, other
	if host {
		guest, server = other, mine
	}
	derive := func(role string) []byte {
		protocol := "TCP"
		if t.UDP {
			protocol = "UDP"
		}
		return mac(t.Secret[:], []byte("PortMate/PM4P/"+role+"/"+protocol), t.Pin[:], guest[:], server[:])
	}
	s := &signedStream{Conn: c, tx: derive("guest"), rx: derive("host")}
	if host {
		s.tx, s.rx = s.rx, s.tx
	}
	return s, nil
}
func tag(key []byte, seq uint64, p []byte) []byte {
	return mac(key, binary.BigEndian.AppendUint64(nil, seq), p)
}
func (s *signedStream) Write(b []byte) (int, error) {
	total := 0
	for len(b) > 0 {
		n := min(len(b), 65535)
		frame := make([]byte, 2+n, 2+n+32)
		binary.BigEndian.PutUint16(frame, uint16(n))
		copy(frame[2:], b[:n])
		frame = append(frame, tag(s.tx, s.send, frame)...)
		if _, err := s.Conn.Write(frame); err != nil {
			return total, err
		}
		s.send++
		total += n
		b = b[n:]
	}
	return total, nil
}

var errAuth = errors.New("record authentication failed")

func (s *signedStream) Read(b []byte) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}
	if len(s.pending) == 0 {
		var size [2]byte
		if _, err := io.ReadFull(s.Conn, size[:]); err != nil {
			return 0, err
		}
		n := int(binary.BigEndian.Uint16(size[:]))
		if n == 0 {
			return 0, errAuth
		}
		frame := make([]byte, 2+n+32)
		copy(frame, size[:])
		if _, err := io.ReadFull(s.Conn, frame[2:]); err != nil {
			return 0, err
		}
		if !hmac.Equal(frame[2+n:], tag(s.rx, s.recv, frame[:2+n])) {
			return 0, errAuth
		}
		s.recv++
		s.pending = frame[2 : 2+n]
	}
	n := copy(b, s.pending)
	s.pending = s.pending[n:]
	return n, nil
}
