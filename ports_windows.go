package main

import (
	"encoding/binary"
	"fmt"
	"net/netip"
	"os"
	"sort"
	"strings"
	"syscall"
	"unsafe"
)

type endpoint struct {
	Key, Name, Proto, Address, Hint string
	PID, Port                       int
	Allowed, New                    bool
}

var iphlp = syscall.NewLazyDLL("iphlpapi.dll")
var image = syscall.NewLazyDLL("kernel32.dll").NewProc("QueryFullProcessImageNameW")

func process(pid int) (string, uint64) {
	h, e := syscall.OpenProcess(0x1000, false, uint32(pid))
	if e != nil {
		return "", 0
	}
	defer syscall.CloseHandle(h)
	var path [2048]uint16
	n := uint32(len(path))
	ok, _, _ := image.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&path[0])), uintptr(unsafe.Pointer(&n)))
	var start, end, kernel, user syscall.Filetime
	if ok == 0 || syscall.GetProcessTimes(h, &start, &end, &kernel, &user) != nil {
		return "", 0
	}
	file := syscall.UTF16ToString(path[:n])
	return file[strings.LastIndex(file, "\\")+1:], uint64(start.HighDateTime)<<32 | uint64(start.LowDateTime)
}
func (p *endpoint) classify() {
	name := strings.ToLower(p.Name)
	switch {
	case p.Proto == "UDP" && (strings.HasPrefix(name, "terraria") || strings.HasPrefix(name, "tmodloader")):
		p.Hint = "泰拉瑞亚请选 TCP"
		return
	case name == "maydayairways.exe" && p.Proto == "UDP" && p.Port == 7777:
		p.Hint = "Mayday · LAN"
	case name == "maydayairways.exe":
		p.Hint = "请选 UDP 7777"
		return
	case p.Proto == "TCP" && p.Port == 7777 && (strings.HasPrefix(name, "terraria") || strings.HasPrefix(name, "tmodloader")):
		p.Hint = "泰拉瑞亚"
	case p.Proto == "TCP" && p.Port == 25565 && strings.HasPrefix(name, "java"):
		p.Hint = "MC Java"
	case p.Proto == "UDP" && p.Port == 19132 && name == "bedrock_server.exe":
		p.Hint = "MC 基岩版"
	case p.Proto == "UDP" && p.Port == 8211 && strings.HasPrefix(name, "palserver"):
		p.Hint = "幻兽帕鲁"
	}
	if (p.Address != "0.0.0.0" && p.Address != "127.0.0.1") || p.Port < 1024 {
		return
	}
	switch p.Port {
	case 1433, 1900, 3306, 3389, 5353, 5355, 5432, 5900, 5985, 5986, 6379, 9229, 25575, 27017:
		return
	}
	switch name {
	case "svchost.exe", "lsass.exe", "services.exe", "wininit.exe":
		return
	}
	p.Allowed = true
}

// IPv4 TCP_TABLE_OWNER_PID_LISTENER and UDP_TABLE_OWNER_PID.
func snapshot() (out []endpoint, err error) {
	for _, proto := range []string{"TCP", "UDP"} {
		proc, stride, off, class := iphlp.NewProc("GetExtendedTcpTable"), 24, 4, uintptr(3)
		if proto == "UDP" {
			proc, stride, off, class = iphlp.NewProc("GetExtendedUdpTable"), 12, 0, 1
		}
		size := uint32(16384)
		for {
			if size > 32<<20 {
				return nil, fmt.Errorf("系统端口表过大")
			}
			b := make([]byte, size)
			rc, _, _ := proc.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&size)), 0, 2, class, 0)
			if rc == 122 {
				continue
			}
			if rc != 0 {
				return nil, syscall.Errno(rc)
			}
			count := int(binary.LittleEndian.Uint32(b))
			for i := 0; i < count; i++ {
				row := b[4+i*stride : 4+(i+1)*stride]
				pid := int(binary.LittleEndian.Uint32(row[stride-4:]))
				if pid <= 4 || pid == os.Getpid() {
					continue
				}
				name, start := process(pid)
				if name == "" {
					continue
				}
				addr := netip.AddrFrom4([4]byte(row[off : off+4])).String()
				port := int(binary.BigEndian.Uint16(row[off+4:]))
				p := endpoint{Name: name, PID: pid, Address: addr, Port: port, Proto: proto, Key: fmt.Sprintf("%d.%d.%s.%s.%d", pid, start, proto, addr, port)}
				p.classify()
				out = append(out, p)
			}
			break
		}
	}
	return
}

func diff(list []endpoint, before map[string]bool) {
	for i := range list {
		list[i].New = before != nil && !before[list[i].Key]
	}
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.Allowed != b.Allowed {
			return a.Allowed
		}
		if a.New != b.New {
			return a.New
		}
		if (a.Hint == "") != (b.Hint == "") {
			return a.Hint != ""
		}
		return a.Name < b.Name
	})
}
func lookup(key string) (endpoint, bool) {
	rows, e := snapshot()
	if e != nil {
		return endpoint{}, false
	}
	for _, p := range rows {
		if p.Key == key && p.Allowed {
			return p, true
		}
	}
	return endpoint{}, false
}

// Windows x64 MIB_IPINTERFACE_ROW, see netioapi.h. The per-family
// NlMtu can differ from the adapter MTU returned by net.Interfaces.
func ipv6MTU(index int) uint32 {
	var row struct {
		Family uint16
		_      [6]byte
		Luid   uint64
		Index  uint32
		_      [132]byte
		NlMtu  uint32
		_      [32]byte
	}
	row.Family = syscall.AF_INET6
	row.Index = uint32(index)
	rc, _, _ := iphlp.NewProc("GetIpInterfaceEntry").Call(uintptr(unsafe.Pointer(&row)))
	if rc != 0 || row.NlMtu == 0xffffffff {
		return 0
	}
	return row.NlMtu
}
