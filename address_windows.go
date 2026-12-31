package main

import (
	"net"
	"net/netip"
	"sort"
	"syscall"
	"unsafe"
)

// MIB_UNICASTIPADDRESS_ROW from netioapi.h (Windows x64).
type unicastRow struct {
	Address                                             syscall.RawSockaddrInet6
	_                                                   [4]byte
	Luid                                                uint64
	Index, PrefixOrigin, SuffixOrigin, Valid, Preferred uint32
	PrefixLength, SkipAsSource                          uint8
	State, Scope                                        uint32
	Created                                             syscall.Filetime
}

var getUnicast = iphlp.NewProc("GetUnicastIpAddressEntry")

type hostAddress struct {
	ip, label string
	rank      int
}

func describeAddress(ip, name string, row *unicastRow) hostAddress {
	kind, rank := "类型未知", 1
	if row != nil {
		switch row.SuffixOrigin {
		case 1, 2, 3, 4:
			kind, rank = "普通地址", 0
		case 5:
			kind, rank = "可能为临时地址", 2 // Random alone is not proof of rotation.
		}
		if row.State != 4 || row.Preferred == 0 || row.SkipAsSource != 0 {
			kind += "（非首选）"
			rank += 3
		}
	}
	return hostAddress{ip, name + " · " + kind + "   " + ip, rank}
}

func addresses() (ips, labels []string) {
	return adapter{}.addresses()
}
func (r adapter) addresses() (ips, labels []string) {
	interfaces, _ := net.Interfaces()
	for _, nic := range interfaces {
		if nic.Flags&net.FlagUp == 0 || (r.Index != 0 && (r.Index != nic.Index || r.Name != nic.Name)) {
			continue
		}
		var group []hostAddress
		addrs, _ := nic.Addrs()
		for _, addr := range addrs {
			p, err := netip.ParsePrefix(addr.String())
			if err != nil || !global(p.Addr()) {
				continue
			}
			ip := p.Addr()
			row := &unicastRow{Index: uint32(nic.Index), Address: syscall.RawSockaddrInet6{Family: syscall.AF_INET6, Addr: ip.As16()}}
			if rc, _, _ := getUnicast.Call(uintptr(unsafe.Pointer(row))); rc != 0 {
				row = nil
			}
			group = append(group, describeAddress(ip.String(), nic.Name, row))
		}
		// Keep adapter order. Only compare addresses on the same adapter.
		sort.SliceStable(group, func(i, j int) bool { return group[i].rank < group[j].rank })
		for _, item := range group {
			ips = append(ips, item.ip)
			labels = append(labels, item.label)
		}
	}
	return
}
