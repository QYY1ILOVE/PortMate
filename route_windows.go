package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"syscall"
)

// Zero is the system route. Snapshot the name as well to reject a reused index.
type adapter struct {
	Index int
	Name  string
}

var errAdapter = errors.New("所选网卡已断开或变更，请在网络检测中重新选择")

func adapters() []adapter {
	out := []adapter{{0, "自动选择（系统路由）"}}
	all, _ := net.Interfaces()
	for _, nic := range all {
		if nic.Flags&net.FlagUp != 0 && nic.Flags&net.FlagLoopback == 0 {
			out = append(out, adapter{nic.Index, nic.Name})
		}
	}
	return out
}

func (r adapter) valid() bool {
	if r.Index == 0 {
		return true
	}
	nic, err := net.InterfaceByIndex(r.Index)
	return err == nil && nic.Name == r.Name && nic.Flags&net.FlagUp != 0
}
func (r adapter) logLabel() string {
	if r.Index == 0 {
		return "系统自动选路"
	}
	return fmt.Sprintf("指定 IPv6 网卡 #%d", r.Index)
}

// Windows IPV6_UNICAST_IF takes a DWORD interface index in host byte order.
// Apply before bind/connect, including the host listener, and verify the setting.
const ipv6UnicastIF = 31

func (r adapter) control(_, _ string, c syscall.RawConn) error {
	if r.Index == 0 {
		return nil
	}
	if !r.valid() {
		return errAdapter
	}
	var optionErr error
	err := c.Control(func(fd uintptr) {
		h := syscall.Handle(fd)
		if optionErr = syscall.SetsockoptInt(h, syscall.IPPROTO_IPV6, ipv6UnicastIF, r.Index); optionErr != nil {
			return
		}
		var actual int
		actual, optionErr = syscall.GetsockoptInt(h, syscall.IPPROTO_IPV6, ipv6UnicastIF)
		if optionErr == nil && actual != r.Index {
			optionErr = errAdapter
		}
	})
	if err != nil {
		return err
	}
	return optionErr
}
func (r adapter) dial(ctx context.Context, network, target string) (net.Conn, error) {
	d := net.Dialer{}
	if r.Index != 0 {
		d.Control = r.control
	}
	return d.DialContext(ctx, network, target)
}
func (r adapter) listen(addr string) (net.Listener, error) {
	lc := net.ListenConfig{}
	if r.Index != 0 {
		lc.Control = r.control
	}
	return lc.Listen(context.Background(), "tcp6", addr)
}
