package main

import (
	"bufio"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"
)

//go:embed index.html
var page []byte

func sameMachine(src, local netip.Addr) bool {
	return src.Unmap().IsLoopback() || src.Unmap() == local.Unmap()
}
func localBindings() []string {
	out := []string{"127.0.0.1"}
	all, _ := net.InterfaceAddrs()
	for _, item := range all {
		p, e := netip.ParsePrefix(item.String())
		if e == nil && p.Addr().Is4() && p.Addr().IsPrivate() {
			out = append(out, p.Addr().String())
		}
	}
	return out
}

type app struct {
	sync.Mutex
	outbound       outboundCheck
	before         map[string]bool
	active         *room
	lastLog        string
	mode, key      string
	expires, alive time.Time
}

func (a *app) close() {
	if a.active != nil {
		a.active.stop()
		a.lastLog = a.active.log.text()
		a.active = nil
	}
	a.mode = ""
	a.key = ""
}

type request struct {
	Op, Key, IP, Invite string
	Port, Limit, Route  int
	Plain               bool
}

func (a *app) run(q request) (map[string]any, error) {
	a.Lock()
	defer a.Unlock()
	a.alive = time.Now()
	res := map[string]any{}
	fail := func(msg string) (map[string]any, error) { return nil, fmt.Errorf("%s", msg) }
	switch q.Op {
	case "select", "network":
		choices := adapters()
		if q.Op == "select" {
			if a.active != nil || a.outbound.running {
				return fail("请先结束会话或等待检测完成")
			}
			i := slices.IndexFunc(choices, func(n adapter) bool { return n.Index == q.Route })
			if i < 0 {
				return fail(errAdapter.Error())
			}
			next := choices[i]
			if q.Route == 0 {
				next = adapter{}
			}
			if a.outbound.route != next {
				a.outbound = outboundCheck{route: next}
			}
		}
		if !a.outbound.route.valid() {
			choices = append(choices, adapter{a.outbound.route.Index, "所选网卡已断开"})
		}
		res["adapters"] = choices
		a.outbound.refresh()
	case "ipv6check":
		if !a.outbound.route.valid() {
			return fail(errAdapter.Error())
		}
		a.outbound.refresh()
		a.startCheck()
	case "scan", "before", "reset":
		rows, e := snapshot()
		if e != nil {
			return fail("无法读取本机端口表 · " + e.Error())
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
		ips, labels := a.outbound.route.addresses()
		res["adapters"] = adapters()
		res["ips"], res["ipLabels"] = ips, labels
		a.outbound.setAddresses(ips)
		res["hostHint"] = hostHint(len(ips) > 0)
		res["bindings"] = localBindings()
	case "host", "join":
		if a.active != nil {
			return fail("请先结束当前会话")
		}
		route := a.outbound.route
		if !route.valid() {
			return fail(errAdapter.Error())
		}
		var e error
		if q.Op == "host" {
			p, ok := lookup(q.Key)
			if !ok {
				return fail("端口已变化或不允许共享，请刷新")
			}
			ip, err := netip.ParseAddr(q.IP)
			if err != nil || !global(ip) {
				return fail("请选择本机公网 IPv6")
			}
			ips, _ := route.addresses()
			if !slices.Contains(ips, ip.String()) {
				return fail("开房地址不属于当前网卡，请重新选择")
			}
			a.active, e = openRoomOn(route, ip, fmt.Sprintf("127.0.0.1:%d", p.Port), func() bool { _, ok := lookup(q.Key); return ok }, p.Proto == "UDP", q.Plain)
			a.key = q.Key
		} else {
			t, err := parse(strings.TrimSpace(q.Invite), false)
			if err != nil {
				return fail(err.Error())
			}
			if t.Plain != q.Plain {
				return fail("传输模式未确认，请核对邀请并确认风险")
			}
			if q.Port != 0 && (q.Port < 1024 || q.Port > 65535) {
				return fail("本地端口范围为 1024 到 65535")
			}
			if q.IP == "" {
				q.IP = "127.0.0.1"
			}
			found := false
			for _, v := range localBindings() {
				if v == q.IP {
					found = true
				}
			}
			if !found {
				return fail("本机 IPv4 地址不可用，请重新选择")
			}
			a.active, e = joinOn(route, t, fmt.Sprintf("%s:%d", q.IP, q.Port))
		}
		if e != nil {
			return fail("监听失败，请检查地址或端口占用 · " + e.Error())
		}
		a.mode = q.Op
		a.expires = time.Now().Add(4 * time.Hour)
	case "limit":
		if a.active == nil || (q.Limit != 0 && q.Limit != 100 && q.Limit != 500 && q.Limit != 1000) {
			return fail("提醒设置不可用")
		}
		a.active.usage.limit = q.Limit
	case "probe":
		if a.active == nil || a.mode != "join" {
			return fail("请先加入好友")
		}
		a.active.probe()
	case "stop":
		a.close()
	case "status":
	case "quit":
		a.close()
		a.alive = time.Time{}
	default:
		return fail("未知操作")
	}
	a.outbound.summary(res)
	res["log"] = a.lastLog
	if m := a.active; m != nil {
		m.usage.sample(time.Now(), res)
		res["plain"] = m.plain
		res["log"] = m.log.text()
		res["protocol"] = m.protocol
		res["testing"] = m.probing.Load()
		res["reach"] = m.reachability()
		res["sent"] = m.sent.Load()
		res["received"] = m.received.Load()
		res["mode"] = a.mode
		res["info"] = m.info
		res["count"] = m.count.Load()
		res["failed"] = m.failed.Load()
		res["until"] = a.expires.Format("15:04")
		if a.mode == "host" {
			res["entry"] = m.ln.Addr().String()
		}
	}
	return res, nil
}
func (a *app) action(w http.ResponseWriter, r *http.Request) {
	var q request
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q) != nil {
		http.Error(w, "请求格式不正确", 400)
		return
	}
	res, err := a.run(q)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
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
	if len(os.Args) == 2 && os.Args[1] == "--desktop" {
		a := &app{alive: time.Now()}
		go a.monitor(true)
		in := bufio.NewScanner(os.Stdin)
		out := json.NewEncoder(os.Stdout)
		for in.Scan() {
			var q request
			if json.Unmarshal(in.Bytes(), &q) != nil {
				return
			}
			data, err := a.run(q)
			if err != nil {
				data = map[string]any{"error": err.Error()}
			}
			if out.Encode(data) != nil || q.Op == "quit" {
				return
			}
		}
		return
	}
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
	a.monitor(false)
}
func (a *app) monitor(desktop bool) {
	for range time.Tick(3 * time.Second) {
		a.Lock()
		if time.Since(a.alive) > 2*time.Minute {
			a.close()
			a.Unlock()
			if desktop {
				continue
			}
			return
		}
		if a.active != nil {
			if !a.active.route.valid() {
				a.active.log.add("指定网卡已断开或变更，会话关闭，未切换网卡")
				a.close()
				a.Unlock()
				continue
			}
			_, ok := lookupIfHosting(a.key)
			if !ok || time.Now().After(a.expires) {
				if !ok {
					a.active.log.add("游戏端口已关闭、进程已变更或无法读取")
				} else {
					a.active.log.add("会话已到期")
				}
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
