/*
Copyright 2024 The Scitix Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/
package collector

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/scitix/sichek/components/ubnet/config"
	"github.com/scitix/sichek/pkg/ascend/dcmi"
	"github.com/scitix/sichek/pkg/ascend/ethtool"
	"github.com/scitix/sichek/pkg/ascend/hccn"
	"github.com/scitix/sichek/pkg/ascend/sysfs"
)

type Sysfs interface {
	Ports() ([]sysfs.Port, error)
	NetdevState(string) (string, error)
}
type StatsReader interface {
	Stats(context.Context, string) (map[string]uint64, error)
}
type ethtoolStats struct{}

func (ethtoolStats) Stats(ctx context.Context, name string) (map[string]uint64, error) {
	return ethtool.Collect(ctx, name, 3*time.Second)
}

type Collector struct {
	dcmi        dcmi.Interface
	hccn        hccn.Runner
	sysfs       Sysfs
	stats       StatsReader
	spec        *config.UbnetSpec
	mu          sync.Mutex
	inFlight    bool
	last        *Snapshot
	staleRounds int
	previous    map[PortKey]map[string]uint64
	previousNic map[string]map[string]uint64
	// speedCache is the last successful slow-sweep sample per port. Non-slow
	// rounds and failed slow sweeps are back-filled from it (spec §5.3 "慢路径
	// 结果缓存到下一次慢路径执行；慢路径失败不清空上一份有效值"). Guarded by mu.
	speedCache map[PortKey]hccn.SpeedInfo
	round      int
	slowEvery  int
}

// New builds a collector. slowEvery is the cadence of the slow speed sweep:
// the sweep runs when (round % slowEvery) == 0, and round is initialised to
// slowEvery-1 so the first collection always includes it.
func New(d dcmi.Interface, h hccn.Runner, s Sysfs, stats StatsReader, spec *config.UbnetSpec, slowEvery int) *Collector {
	if stats == nil {
		stats = ethtoolStats{}
	}
	if slowEvery < 1 {
		slowEvery = 1
	}
	return &Collector{dcmi: d, hccn: h, sysfs: s, stats: stats, spec: spec, previous: map[PortKey]map[string]uint64{}, previousNic: map[string]map[string]uint64{}, speedCache: map[PortKey]hccn.SpeedInfo{}, slowEvery: slowEvery, round: slowEvery - 1}
}
func (c *Collector) Collect(ctx context.Context) (*Snapshot, error) {
	c.mu.Lock()
	if c.inFlight {
		if c.last == nil {
			c.mu.Unlock()
			return nil, fmt.Errorf("ubnet collection already in flight")
		}
		out := clone(c.last)
		out.Stale = true
		c.staleRounds++
		out.StaleRounds = c.staleRounds
		c.mu.Unlock()
		return out, nil
	}
	c.inFlight = true
	c.round++
	c.mu.Unlock()
	defer func() { c.mu.Lock(); c.inFlight = false; c.mu.Unlock() }()
	out := c.collectOnce(ctx)
	c.mu.Lock()
	// Rounds without the slow sweep have no "speed" key: carry the last
	// sweep's state forward so the source series does not flap and a
	// failed sweep stays failed until the next one (spec §5.3).
	if _, ok := out.Collection["speed"]; !ok && c.last != nil {
		if prev, ok := c.last.Collection["speed"]; ok {
			out.Collection["speed"] = prev
		}
	}
	out.StaleRounds = 0
	c.last = clone(out)
	c.staleRounds = 0
	c.mu.Unlock()
	return out, nil
}

// collectOnce never fails: every read failure is recorded in the snapshot's
// Collection states or per-device errors, so the caller always gets a snapshot.
func (c *Collector) collectOnce(ctx context.Context) *Snapshot {
	out := &Snapshot{Time: time.Now(), Collection: map[string]CollectionState{}}
	// Network driver/firmware version: one call per round, report-only (design
	// §5.3); a failure leaves the fields empty and fails no source.
	if v, err := c.hccn.Version(ctx, 0); err == nil {
		out.NetworkDriver = strings.TrimSpace(v.Driver)
		out.NetworkFirmware = strings.TrimSpace(v.Firmware)
	}
	hosts, err := c.sysfs.Ports()
	if err != nil {
		out.Collection["sysfs"] = CollectionState{Error: err.Error()}
		return out
	}
	out.Collection["sysfs"] = CollectionState{Success: true, LastSuccess: time.Now()}
	nicFailed := 0
	for _, host := range hosts {
		h := HostPortSnapshot{Name: host.Name, State: host.State, PhysState: host.PhysState, Rate: host.Rate, LinkLayer: host.LinkLayer, Netdev: host.Netdev}
		h.RateGbps, _ = ParseRateGbps(host.Rate)
		h.OperState, _ = c.sysfs.NetdevState(host.Netdev)
		counters, statsErr := c.stats.Stats(ctx, host.Netdev)
		c.mu.Lock()
		if statsErr != nil || counters == nil {
			nicFailed++
			h.Counters = map[string]uint64{}
			h.CounterDelta = map[string]uint64{}
		} else {
			// Delta is computed on the raw counters, then both the snapshot's
			// counters and its delta are narrowed to the error-class subset
			// (see KeepNICCounter). The baseline only needs the kept keys.
			raw := copyCounters(counters)
			rawDelta := delta(raw, c.previousNic[host.Netdev])
			h.Counters = filterNICCounters(raw)
			h.CounterDelta = filterNICCounters(rawDelta)
			c.previousNic[host.Netdev] = copyCounters(h.Counters)
		}
		c.mu.Unlock()
		out.HostPorts = append(out.HostPorts, h)
	}
	// A single failed `ethtool -S` stays visible in the port's empty counter
	// maps; the source only fails when every host port's read failed.
	if len(hosts) > 0 && nicFailed >= len(hosts) {
		out.Collection["nic"] = CollectionState{Error: fmt.Sprintf("ethtool stats read failed on %d/%d ports", nicFailed, len(hosts))}
	} else {
		out.Collection["nic"] = partialState(len(hosts), nicFailed)
	}
	ids, err := c.dcmi.DeviceList()
	if err != nil {
		out.Collection["ports"] = CollectionState{Error: err.Error()}
		return out
	}
	if len(ids) == 0 && c.spec != nil && c.spec.HRN5Count > 0 {
		out.Collection["ports"] = CollectionState{Error: "DCMI enumerated 0 devices"}
		return out
	}
	out.Devices = make([]DeviceSnapshot, len(ids))
	devicePorts := make([][]PortSnapshot, len(ids))
	var wg sync.WaitGroup
	var mu sync.Mutex
	speedAttempted := 0
	speedFailed := 0
	statsFailed := 0
	for i, id := range ids {
		wg.Add(1)
		go func(i, id int) {
			defer wg.Done()
			dev := DeviceSnapshot{ID: id}
			ports, portErr := c.dcmi.PortList(id)
			if portErr != nil {
				dev.Errors = append(dev.Errors, "port_list: "+portErr.Error())
			} else {
				dev.PortListOK = true
			}
			info, devInfoErr := c.hccn.DevInfo(ctx, id)
			if devInfoErr != nil {
				dev.Errors = append(dev.Errors, "dev_info: "+devInfoErr.Error())
			} else {
				dev.DevInfoOK = true
			}
			var snaps []PortSnapshot
			for _, p := range ports {
				if p.Mode != 0 {
					continue
				}
				dev.PortCount++
				stats, statsErr := c.dcmi.PortPktStats(id, p.UDie, p.Port)
				snap := PortSnapshot{Key: PortKey{id, p.UDie, p.Port}, Mode: p.Mode}
				if statsErr != nil {
					mu.Lock()
					statsFailed++
					mu.Unlock()
					snap.Counters = map[string]uint64{}
					snap.CounterDelta = map[string]uint64{}
				} else {
					if len(stats.Counters) > 0 {
						snap.Counters = copyCounters(stats.Counters)
					} else {
						snap.Counters = map[string]uint64{"crc_error_sum": stats.CRCErrorSum, "core_mib_rxpfcpkts": stats.CoreMIBRxPFCPkts, "rxdma_icrc_err_cnt_queue_0": stats.RXDMAICRCErrQueue0}
					}
					c.mu.Lock()
					prev := c.previous[snap.Key]
					snap.CounterDelta = delta(snap.Counters, prev)
					c.previous[snap.Key] = copyCounters(snap.Counters)
					c.mu.Unlock()
				}
				if devInfoErr == nil {
					for _, link := range info.Ports {
						if link.UDie == p.UDie && link.Port == p.Port {
							snap.LinkStatus = link.LinkStatus
							snap.SpeedAbilityGbps = link.SpeedAbilityGbps
						}
					}
				}
				if c.round%c.slowEvery == 0 {
					speed, err := c.hccn.Speed(ctx, id, p.UDie, p.Port)
					mu.Lock()
					speedAttempted++
					if err != nil {
						speedFailed++
					}
					mu.Unlock()
					if err == nil {
						snap.SpeedGbps = speed.SpeedGbps
						snap.CapWidth = speed.CapWidth
						snap.Width = speed.Width
						snap.SpeedStatus = speed.Status
						c.mu.Lock()
						c.speedCache[snap.Key] = speed
						c.mu.Unlock()
					}
				}
				snaps = append(snaps, snap)
			}
			out.Devices[i] = dev
			devicePorts[i] = snaps
		}(i, id)
	}
	wg.Wait()
	for _, snaps := range devicePorts {
		out.Ports = append(out.Ports, snaps...)
	}
	c.backfillSpeed(out)
	out.Collection["ports"] = collectionState(len(out.Devices), countDevices(out.Devices, func(d DeviceSnapshot) bool { return !d.PortListOK }), "port enumeration failed")
	out.Collection["link"] = collectionState(len(out.Devices), countDevices(out.Devices, func(d DeviceSnapshot) bool { return !d.DevInfoOK }), "dev_info read failed")
	// All-or-nothing like ports/link: one port whose stats read failed keeps
	// the source successful (its empty counter maps show the gap).
	if len(out.Ports) > 0 && statsFailed >= len(out.Ports) {
		out.Collection["counters"] = CollectionState{Error: fmt.Sprintf("port stats read failed on %d/%d ports", statsFailed, len(out.Ports))}
	} else {
		out.Collection["counters"] = partialState(len(out.Ports), statsFailed)
	}
	// Same all-fail rule as ports/link/counters/nic (spec §6.2: collect flags
	// hccn_tool only when it cannot run or every call failed); a single port's
	// flake keeps the source successful and that port's speed stays unknown.
	if speedAttempted > 0 {
		if speedFailed >= speedAttempted {
			out.Collection["speed"] = CollectionState{Error: fmt.Sprintf("speed read failed on %d/%d ports", speedFailed, speedAttempted)}
		} else {
			out.Collection["speed"] = partialState(speedAttempted, speedFailed)
		}
	}
	return out
}

// backfillSpeed copies the last successful slow-sweep sample onto every port
// of this round that has no fresh speed (a non-slow round, or a slow round in
// which that port's hccn.Speed call failed), and drops cache entries for ports
// that are no longer present so a reused key never shows a stale value.
func (c *Collector) backfillSpeed(out *Snapshot) {
	present := make(map[PortKey]bool, len(out.Ports))
	for _, p := range out.Ports {
		present[p.Key] = true
	}
	c.mu.Lock()
	for key := range c.speedCache {
		if !present[key] {
			delete(c.speedCache, key)
		}
	}
	c.mu.Unlock()
	for i := range out.Ports {
		p := &out.Ports[i]
		if p.SpeedGbps > 0 || p.CapWidth > 0 || p.Width > 0 || p.SpeedStatus != "" {
			continue
		}
		c.mu.Lock()
		cached, ok := c.speedCache[p.Key]
		c.mu.Unlock()
		if !ok {
			continue
		}
		p.SpeedGbps = cached.SpeedGbps
		p.CapWidth = cached.CapWidth
		p.Width = cached.Width
		p.SpeedStatus = cached.Status
		p.SpeedCached = true
	}
}

// Resample re-reads only the port packet counters and NIC stats of the
// already-enumerated devices and host ports, then recomputes their deltas
// against the baselines stored by Collect. It skips DevInfo, Speed and all
// enumeration, does not advance the collection round, and keeps the same
// in-flight guard as Collect: when a round is in flight the last snapshot is
// returned unchanged (not marked stale). A source whose re-read fails keeps
// its previous counters and delta, and the stored baseline is left untouched.
func (c *Collector) Resample(ctx context.Context) (*Snapshot, error) {
	c.mu.Lock()
	if c.last == nil {
		c.mu.Unlock()
		return nil, fmt.Errorf("ubnet resample: no baseline snapshot")
	}
	if c.inFlight {
		out := clone(c.last)
		c.mu.Unlock()
		return out, nil
	}
	c.inFlight = true
	base := clone(c.last)
	c.mu.Unlock()
	defer func() { c.mu.Lock(); c.inFlight = false; c.mu.Unlock() }()
	out := base
	if ctx.Err() != nil {
		return out, nil
	}
	var succeeded atomic.Bool
	for i := range out.HostPorts {
		h := &out.HostPorts[i]
		counters, err := c.stats.Stats(ctx, h.Netdev)
		c.mu.Lock()
		if err == nil && counters != nil {
			raw := copyCounters(counters)
			rawDelta := delta(raw, c.previousNic[h.Netdev])
			h.Counters = filterNICCounters(raw)
			h.CounterDelta = filterNICCounters(rawDelta)
			c.previousNic[h.Netdev] = copyCounters(h.Counters)
			succeeded.Store(true)
		}
		c.mu.Unlock()
	}
	var wg sync.WaitGroup
	for i := range out.Ports {
		p := &out.Ports[i]
		key := p.Key
		wg.Add(1)
		go func(i int, p *PortSnapshot, key PortKey) {
			defer wg.Done()
			stats, err := c.dcmi.PortPktStats(key.Device, key.UDie, key.Port)
			c.mu.Lock()
			defer c.mu.Unlock()
			if err != nil {
				return
			}
			if len(stats.Counters) > 0 {
				p.Counters = copyCounters(stats.Counters)
			} else {
				p.Counters = map[string]uint64{"crc_error_sum": stats.CRCErrorSum, "core_mib_rxpfcpkts": stats.CoreMIBRxPFCPkts, "rxdma_icrc_err_cnt_queue_0": stats.RXDMAICRCErrQueue0}
			}
			p.CounterDelta = delta(p.Counters, c.previous[key])
			c.previous[key] = copyCounters(p.Counters)
			succeeded.Store(true)
		}(i, p, key)
	}
	wg.Wait()
	// Nothing was re-read: the snapshot must not look fresher than its data.
	if succeeded.Load() {
		out.Time = time.Now()
	}
	return out, nil
}

// collectionState marks a collection source failed only when every enumerated
// device failed it; a single-device failure stays visible in DeviceSnapshot.
func collectionState(total, failed int, prefix string) CollectionState {
	if total > 0 && failed >= total {
		return CollectionState{Error: fmt.Sprintf("%s on %d/%d devices", prefix, failed, total)}
	}
	state := CollectionState{Success: true, LastSuccess: time.Now()}
	if total > 0 && failed > 0 {
		state.Partial = true
		state.PartialErrors = failed
	}
	return state
}

// partialState returns a successful state that records a partial failure when
// some but not all of total failed.
func partialState(total, failed int) CollectionState {
	state := CollectionState{Success: true, LastSuccess: time.Now()}
	if total > 0 && failed > 0 {
		state.Partial = true
		state.PartialErrors = failed
	}
	return state
}
func countDevices(devices []DeviceSnapshot, pred func(DeviceSnapshot) bool) int {
	n := 0
	for _, d := range devices {
		if pred(d) {
			n++
		}
	}
	return n
}
func delta(now, prev map[string]uint64) map[string]uint64 {
	out := map[string]uint64{}
	for k, v := range now {
		if old, ok := prev[k]; ok && v >= old {
			out[k] = v - old
		} else {
			// First sample or counter reset: no countable delta.
			out[k] = 0
		}
	}
	return out
}
func copyCounters(in map[string]uint64) map[string]uint64 {
	out := map[string]uint64{}
	for k, v := range in {
		out[k] = v
	}
	return out
}
func clone(in *Snapshot) *Snapshot {
	if in == nil {
		return nil
	}
	out := *in
	out.Devices = append([]DeviceSnapshot(nil), in.Devices...)
	out.Ports = make([]PortSnapshot, len(in.Ports))
	for i, p := range in.Ports {
		p.Counters = copyCounters(p.Counters)
		p.CounterDelta = copyCounters(p.CounterDelta)
		out.Ports[i] = p
	}
	out.HostPorts = make([]HostPortSnapshot, len(in.HostPorts))
	for i, h := range in.HostPorts {
		h.Counters = copyCounters(h.Counters)
		h.CounterDelta = copyCounters(h.CounterDelta)
		out.HostPorts[i] = h
	}
	out.Collection = map[string]CollectionState{}
	for k, v := range in.Collection {
		out.Collection[k] = v
	}
	return &out
}
