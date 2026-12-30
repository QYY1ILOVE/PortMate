package main

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestFixture(t *testing.T) {
	if os.Getenv("PM_FIXTURE") == "" {
		t.Skip()
	}
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	u, e := net.ListenPacket("udp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer u.Close()
	fmt.Println(l.Addr(), u.LocalAddr())
	io.Copy(io.Discard, os.Stdin)
}
func TestDetect(t *testing.T) {
	before, e := snapshot()
	if e != nil {
		t.Fatal(e)
	}
	base := map[string]bool{}
	for _, p := range before {
		base[p.Key] = true
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestFixture$")
	cmd.Env = append(os.Environ(), "PM_FIXTURE=yes")
	in, _ := cmd.StdinPipe()
	defer in.Close()
	out, _ := cmd.StdoutPipe()
	if e := cmd.Start(); e != nil {
		t.Fatal(e)
	}
	line, _ := bufio.NewReader(out).ReadString('\n')
	rows, e := snapshot()
	if e != nil {
		t.Fatal(e)
	}
	diff(rows, base)
	found := map[string]bool{}
	for _, p := range rows {
		if p.PID == cmd.Process.Pid && p.New && strings.Contains(line, fmt.Sprintf("%s:%d", p.Address, p.Port)) && p.Allowed {
			found[p.Proto] = true
		}
	}
	in.Close()
	cmd.Wait()
	if !found["TCP"] || !found["UDP"] {
		t.Fatal(found)
	}
	rows, e = snapshot()
	if e != nil {
		t.Fatal(e)
	}
	for _, p := range rows {
		if p.PID == cmd.Process.Pid {
			t.Fatal("stale listener")
		}
	}
}
func TestRelay(t *testing.T)      { testRelayMode(t, false) }
func TestPlainRelay(t *testing.T) { testRelayMode(t, true) }
func testRelayMode(t *testing.T, plain bool) {
	game, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer game.Close()
	r, e := openRoom(netip.IPv6Loopback(), game.Addr().String(), func() bool { return true }, false, plain)
	if e != nil {
		t.Fatal(e)
	}
	defer r.stop()
	if _, e = parse(r.info, false); e == nil {
		t.Fatal("non-global invitation accepted")
	}
	for _, mode := range []string{"pin", "secret", "roundtrip"} {
		t.Run(mode, func(t *testing.T) {
			ticket, e := parse(r.info, true)
			if e != nil {
				t.Fatal(e)
			}
			if mode == "pin" {
				ticket.Pin[0] ^= 1
			}
			if mode == "secret" {
				ticket.Secret[0] ^= 1
			}
			j, e := join(ticket, "127.0.0.1:0")
			if e != nil {
				t.Fatal(e)
			}
			defer j.stop()
			c, e := net.Dial("tcp4", j.info)
			if e != nil {
				t.Fatal(e)
			}
			defer c.Close()
			c.SetDeadline(time.Now().Add(4 * time.Second))
			c.Write([]byte("play"))
			if mode != "roundtrip" {
				if _, e = c.Read(make([]byte, 1)); e == nil {
					t.Fatal("invalid invitation")
				}
				game.(*net.TCPListener).SetDeadline(time.Now().Add(150 * time.Millisecond))
				if s, e := game.Accept(); e == nil {
					s.Close()
					t.Fatal("reached game")
				}
				return
			}
			game.(*net.TCPListener).SetDeadline(time.Now().Add(4 * time.Second))
			s, e := game.Accept()
			if e != nil {
				t.Fatal(e)
			}
			defer s.Close()
			s.SetDeadline(time.Now().Add(4 * time.Second))
			b := make([]byte, 4)
			if _, e = io.ReadFull(s, b); e != nil || string(b) != "play" {
				t.Fatal(e)
			}
			s.Write([]byte("pong"))
			if _, e = io.ReadFull(c, b); e != nil || string(b) != "pong" {
				t.Fatal(e)
			}
			r.stop()
			if _, e = c.Read(b); e == nil {
				t.Fatal("not closed")
			}
		})
	}
}
func TestLocalOnly(t *testing.T) {
	a := new(app)
	h := a.handler("127.0.0.1:1234", "key")
	for _, origin := range []string{"https://example.org", "http://127.0.0.1:1234"} {
		req := httptest.NewRequest("POST", "http://127.0.0.1:1234/api", strings.NewReader(`{"op":"status"}`))
		req.Header.Set("Origin", origin)
		if origin != "http://127.0.0.1:1234" {
			req.Header.Set("X-PortMate", "key")
		}
		w := httptest.NewRecorder()
		h(w, req)
		if w.Code != 403 {
			t.Fatal(w.Code)
		}
	}
}
