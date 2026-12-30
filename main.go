package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os/exec"
	"strings"
	"sync"
	"time"
)

//go:embed index.html
var page []byte

func addresses() (out []string) {
	all, _ := net.InterfaceAddrs()
	for _, a := range all {
		p, e := netip.ParsePrefix(a.String())
		if e == nil && global(p.Addr()) {
			out = append(out, p.Addr().String())
		}
	}
	return
}

type app struct {
	sync.Mutex
	before         map[string]bool
	active         *room
	mode, key      string
	expires, alive time.Time
}

func (a *app) close() {
	if a.active != nil {
		a.active.stop()
		a.active = nil
	}
	a.mode = ""
	a.key = ""
}
func (a *app) action(w http.ResponseWriter, r *http.Request) {
	a.Lock()
	defer a.Unlock()
	a.alive = time.Now()
	var q struct {
		Op, Key, IP, Invite string
		Port                int
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q) != nil {
		http.Error(w, "请求格式不正确", 400)
		return
	}
	res := map[string]any{}
	fail := func(msg string) { http.Error(w, msg, 400) }
	switch q.Op {
	case "scan", "before", "reset":
		rows, e := snapshot()
		if e != nil {
			fail("无法读取本机端口表 · " + e.Error())
			return
		}
		if q.Op == "before" {
			a.before = map[string]bool{}
			for _, p := range rows {
				a.before[p.Key] = true
			}
		}
		if q.Op == "reset" {
			a.before = nil
		}
		diff(rows, a.before)
		res["rows"] = rows
		res["base"] = a.before != nil
		res["ips"] = addresses()
	case "host", "join":
		if a.active != nil {
			fail("请先结束当前会话")
			return
		}
		var e error
		if q.Op == "host" {
			p, ok := lookup(q.Key)
			if !ok {
				fail("端口已变化或不允许共享，请刷新")
				return
			}
			ip, err := netip.ParseAddr(q.IP)
			if err != nil || !global(ip) {
				fail("请选择本机公网 IPv6")
				return
			}
			a.active, e = host(ip, fmt.Sprintf("127.0.0.1:%d", p.Port), func() bool { _, ok := lookup(q.Key); return ok })
			a.key = q.Key
		} else {
			t, err := parse(strings.TrimSpace(q.Invite), false)
			if err != nil {
				fail(err.Error())
				return
			}
			if q.Port < 1024 || q.Port > 65535 {
				fail("本地端口范围为 1024 到 65535")
				return
			}
			a.active, e = join(t, fmt.Sprintf("127.0.0.1:%d", q.Port))
		}
		if e != nil {
			fail("监听失败，请检查地址或端口占用 · " + e.Error())
			return
		}
		a.mode = q.Op
		a.expires = time.Now().Add(4 * time.Hour)
	case "stop":
		a.close()
	case "status":
	case "quit":
		a.close()
		a.alive = time.Time{}
	default:
		fail("未知操作")
		return
	}
	if m := a.active; m != nil {
		res["mode"] = a.mode
		res["info"] = m.info
		res["count"] = m.count.Load()
		res["failed"] = m.failed.Load()
		res["until"] = a.expires.Format("15:04")
		if a.mode == "host" {
			res["entry"] = m.ln.Addr().String()
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(res)
}

func (a *app) handler(addr, secret string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		if r.Host != addr {
			http.Error(w, "Forbidden", 403)
			return
		}
		if r.Method == "GET" && r.URL.Path == "/" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write(page)
			return
		}
		if r.Method != "POST" || r.URL.Path != "/api" || r.Header.Get("Origin") != "http://"+addr || r.Header.Get("X-PortMate") != secret {
			http.Error(w, "Forbidden", 403)
			return
		}
		a.action(w, r)
	}
}
func main() {
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		panic(e)
	}
	addr, secret := l.Addr().String(), rand.Text()
	a := &app{alive: time.Now()}
	server := http.Server{Handler: a.handler(addr, secret), ReadTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second}
	url := "http://" + addr + "/#" + secret
	fmt.Println("PortMate  |  " + url + "\nKeep this window open. Close it to stop.")
	go server.Serve(l)
	exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url).Start()
	for range time.Tick(3 * time.Second) {
		a.Lock()
		if time.Since(a.alive) > 2*time.Minute {
			a.close()
			a.Unlock()
			return
		}
		if a.active != nil {
			_, ok := lookupIfHosting(a.key)
			if !ok || time.Now().After(a.expires) {
				a.close()
			}
		}
		a.Unlock()
	}
}
func lookupIfHosting(key string) (endpoint, bool) {
	if key == "" {
		return endpoint{}, true
	}
	return lookup(key)
}
