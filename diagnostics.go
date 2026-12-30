package main

import (
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// Only handshake byte counts are logged, never the data itself.
type handshakeConn struct {
	net.Conn
	tx, rx atomic.Int64
}

func (c *handshakeConn) Read(b []byte) (int, error) {
	n, e := c.Conn.Read(b)
	c.rx.Add(int64(n))
	return n, e
}
func (c *handshakeConn) Write(b []byte) (int, error) {
	n, e := c.Conn.Write(b)
	c.tx.Add(int64(n))
	return n, e
}
func (a *attempt) handshakeStats(c *handshakeConn) {
	a.log(fmt.Sprintf("TLS 握手阶段 · 写入 %d B / 读到 %d B", c.tx.Load(), c.rx.Load()))
}

// No raw network errors, credentials, process names, addresses or game payloads.
type journal struct {
	sync.Mutex
	rows []string
}

func (j *journal) add(text string) {
	j.Lock()
	defer j.Unlock()
	if len(j.rows) >= 180 {
		j.rows = j.rows[1:]
	}
	j.rows = append(j.rows, time.Now().Format("15:04:05.000")+"  "+text)
}
func (j *journal) text() string {
	j.Lock()
	defer j.Unlock()
	return strings.Join(j.rows, "\r\n")
}

type attempt struct {
	room    *room
	id      uint64
	started time.Time
}

func (r *room) trace(event string) *attempt {
	a := &attempt{r, r.seq.Add(1), time.Now()}
	a.log(event)
	return a
}
func (a *attempt) log(s string) {
	a.room.log.add(fmt.Sprintf("#%d +%dms  %s", a.id, time.Since(a.started).Milliseconds(), s))
}

var errPin = errors.New("certificate pin mismatch")

func reason(err error) string {
	var n net.Error
	var code syscall.Errno
	switch {
	case err == nil:
		return "正常结束"
	case errors.Is(err, errPin):
		return "房主证书指纹不符，请核对邀请"
	case errors.Is(err, io.EOF):
		return "对端关闭连接"
	case errors.Is(err, net.ErrClosed):
		return "本地连接已关闭"
	case errors.As(err, &n) && n.Timeout():
		return "等待超时"
	case errors.As(err, &code):
		hint := map[syscall.Errno]string{10061: "连接被拒绝", 10054: "连接被重置", 10060: "连接超时", 10051: "网络不可达", 10065: "主机不可达", 10013: "系统拒绝访问", 10048: "端口占用", 10049: "地址不可用"}[code]
		return fmt.Sprintf("Windows %d %s", code, hint)
	case strings.Contains(err.Error(), "tls:"):
		return "TLS 协议错误，请检查双方版本或代理"
	}
	return "数据不完整或协议不匹配"
}
func (a *attempt) failure(stage string, err error) error {
	msg := "失败 · " + stage
	if err != nil {
		msg += " · " + reason(err)
	}
	a.log(msg)
	return errors.New(msg)
}

type meter struct {
	io.Writer
	a     *attempt
	sent  bool
	first bool
}

func (m *meter) Write(p []byte) (int, error) {
	n, e := m.Writer.Write(p)
	if n > 0 {
		s := "收到对端游戏数据"
		if m.sent {
			m.a.room.sent.Add(uint64(n))
			s = "发出本机游戏数据"
		} else {
			m.a.room.received.Add(uint64(n))
		}
		if !m.first {
			m.first = true
			m.a.log(s)
		}
	}
	return n, e
}
