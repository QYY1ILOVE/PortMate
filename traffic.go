package main

import (
	"sync/atomic"
	"time"
)

// Transport counters belong to a room, not individual game connections.
// Sampling and notification state are serialized by app.run.
type traffic struct {
	up, down         atomic.Uint64
	start, last      time.Time
	prevUp, prevDown uint64
	upload, download float64
	limit            int
	warned           map[int]bool
}

func (u *traffic) sample(now time.Time, out map[string]any) {
	tx, rx := u.up.Load(), u.down.Load()
	seconds := now.Sub(u.start).Seconds()
	if u.last.IsZero() {
		u.last = u.start
	}
	if elapsed := now.Sub(u.last).Seconds(); elapsed >= 0.5 {
		u.upload = float64(tx-u.prevUp) / elapsed
		u.download = float64(rx-u.prevDown) / elapsed
		u.last, u.prevUp, u.prevDown = now, tx, rx
	}
	out["seconds"] = int64(seconds)
	out["tx"], out["rx"] = tx, rx
	out["upRate"], out["downRate"] = u.upload, u.download
	if seconds >= 5 {
		out["hourly"] = float64(tx+rx) * 3600 / seconds
	}
	out["limit"] = u.limit
	if u.limit > 0 && !u.warned[u.limit] && tx+rx >= uint64(u.limit)*1000000 {
		if u.warned == nil {
			u.warned = map[int]bool{}
		}
		u.warned[u.limit] = true
		out["alert"] = u.limit
	}
}
