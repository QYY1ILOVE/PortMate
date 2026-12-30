package main

import (
	"bytes"
	"io"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestTrafficLimits(t *testing.T) {
	start := time.Now()
	u := traffic{start: start}
	sample := func(seconds int) map[string]any {
		out := map[string]any{}
		u.sample(start.Add(time.Duration(seconds)*time.Second), out)
		return out
	}
	u.up.Add(60000000)
	u.down.Add(40000000)
	got := sample(10)
	if got["alert"] != nil || got["upRate"] != 6000000.0 || got["downRate"] != 4000000.0 || got["hourly"] != 36000000000.0 {
		t.Fatal(got)
	}
	for _, limit := range []int{100, 500, 1000} {
		u.limit = limit
		if limit > 100 && sample(11)["alert"] != nil {
			t.Fatal("early")
		}
		u.down.Store(uint64(limit)*1000000 - 60000000)
		if sample(12)["alert"] != limit || sample(13)["alert"] != nil {
			t.Fatal(limit)
		}
	}
	u.limit = 100
	if sample(14)["alert"] != nil {
		t.Fatal("duplicate")
	}
	fresh := newRoom(false)
	if fresh.usage.up.Load() != 0 || fresh.usage.limit != 0 || fresh.usage.warned != nil {
		t.Fatal("room leak")
	}
}

func TestTransportAccounting(t *testing.T) {
	for _, plain := range []bool{true, false} {
		h, err := openRoom(netip.IPv6Loopback(), "127.0.0.1:7777", func() bool { return true }, false, plain)
		if err != nil {
			t.Fatal(err)
		}
		defer h.stop()
		tk, err := parse(h.info, true)
		if err != nil || tk.Plain != plain {
			t.Fatal("mode")
		}
		other := "PX4-"
		if plain {
			other = "PM4-"
		}
		if _, err = parse(other+h.info[4:], true); err == nil {
			t.Fatal("changed prefix")
		}
		for i := 1; i <= 2; i++ {
			j, err := join(tk, "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			if err = j.connect(nil); err != nil {
				t.Fatal(err)
			}
			j.stop()
			if j.usage.up.Load() <= 7064 || j.usage.down.Load() <= 7064 || j.sent.Load() != 0 || j.received.Load() != 0 {
				t.Fatal("missing overhead or probe reached game")
			}
			if h.usage.down.Load() != uint64(i)*j.usage.up.Load() {
				t.Fatal("unexpected aggregate")
			}
			if strings.Contains(j.log.text(), h.info) || !strings.Contains(j.log.text(), "1704 B") {
				t.Fatal("log")
			}
		}
		if plain {
			tk.Secret[0] ^= 1
			j, err := join(tk, "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer j.stop()
			if j.connect(nil) == nil {
				t.Fatal("wrong secret accepted")
			}
		}
	}
}

type memoryConn struct {
	net.Conn
	buf bytes.Buffer
}

func (c *memoryConn) Write(b []byte) (int, error) { return c.buf.Write(b) }
func (c *memoryConn) Read(b []byte) (int, error)  { return c.buf.Read(b) }
func TestCompatAuthentication(t *testing.T) {
	tk := ticket{Secret: [32]byte{123, 42, 31}}
	c := &memoryConn{}
	c.buf.Write(make([]byte, 32))
	w, err := beginCompat(c, tk, true)
	if err != nil {
		t.Fatal(err)
	}
	w.Write([]byte("play"))
	data := bytes.Clone(c.buf.Bytes())
	if bytes.Contains(data, tk.Secret[:]) {
		t.Fatal("secret in plaintext")
	}
	frame := data[32:]
	c.buf.Reset()
	c.buf.Write(frame)
	c.buf.Write(frame)
	r := &signedStream{Conn: c, rx: w.tx}
	b := make([]byte, 4)
	if _, err = io.ReadFull(r, b); err != nil || string(b) != "play" {
		t.Fatal(err)
	}
	if _, err = r.Read(b); err != errAuth {
		t.Fatal("replay")
	}
	c.buf.Reset()
	c.buf.Write(make([]byte, 32))
	next, err := beginCompat(c, tk, true)
	if err != nil {
		t.Fatal(err)
	}
	c.buf.Reset()
	c.buf.Write(frame)
	r = &signedStream{Conn: c, rx: next.tx}
	if _, err = r.Read(b); err != errAuth {
		t.Fatal("cross-session replay")
	}
	frame[2] ^= 1
	c.buf.Reset()
	c.buf.Write(frame)
	r = &signedStream{Conn: c, rx: w.tx}
	if _, err = r.Read(b); err != errAuth {
		t.Fatal("corrupt frame")
	}
}
