package main

import (
	"strings"
	"testing"
)

func TestHostAddressLabels(t *testing.T) {
	row := &unicastRow{State: 4, Preferred: 3600, SuffixOrigin: 4}
	normal := describeAddress("2001:db8::1", "WLAN", row)
	row.SuffixOrigin = 5
	temp := describeAddress("2001:db8::2", "WLAN", row)
	if normal.rank >= temp.rank || !strings.Contains(normal.label, "普通地址") || !strings.Contains(temp.label, "临时地址") || temp.ip != "2001:db8::2" {
		t.Fatal(normal, temp)
	}
	row.SuffixOrigin = 4
	row.State = 3
	if describeAddress("a", "WLAN", row).rank <= temp.rank {
		t.Fatal("deprecated address preferred")
	}
	if !strings.Contains(describeAddress("b", "WLAN", nil).label, "未知") {
		t.Fatal("missing metadata")
	}
}
func TestLocalAddressChoices(t *testing.T) {
	ips, labels := addresses()
	if len(ips) != len(labels) {
		t.Fatal("mismatched list")
	}
	for i, ip := range ips {
		if !strings.HasSuffix(labels[i], ip) {
			t.Fatal("wrong display order")
		}
	}
}
