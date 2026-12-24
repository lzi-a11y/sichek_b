package collector

import (
	"context"
	"fmt"
	"sync"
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
	round       int
	slowEvery   int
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
	return &Collector{dcmi: d, hccn: h, sysfs: s, stats: stats, spec: spec, previous: map[PortKey]map[string]uint64{}, previousNic: map[string]map[string]uint64{}, slowEvery: slowEvery, round: slowEvery - 1}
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
	out, err := c.collectOnce(ctx)
	c.mu.Lock()
	if err == nil {
		out.StaleRounds = 0
		c.last = clone(out)
		c.staleRounds = 0
	} else if c.last != nil {
		fallback := clone(c.last)
		fallback.Stale = true
		c.staleRounds++
		fallback.StaleRounds = c.staleRounds
		out = fallback
	}
	c.mu.Unlock()
	return out, err
}
func (c *Collector) collectOnce(ctx context.Context) (*Snapshot, error) {
	out := &Snapshot{Time: time.Now(), Collection: map[string]CollectionState{}}
	hosts, err := c.sysfs.Ports()
	if err != nil {
		out.Collection["sysfs"] = CollectionState{Error: err.Error()}
		return out, nil
	}
	out.Collection["sysfs"] = CollectionState{Success: true, LastSuccess: time.Now()}
	for _, host := range hosts {
		h := HostPortSnapshot{Name: host.Name, State: host.State, PhysState: host.PhysState, Rate: host.Rate, LinkLayer: host.LinkLayer, Netdev: host.Netdev}
		h.OperState, _ = c.sysfs.NetdevState(host.Netdev)
		counters, statsErr := c.stats.Stats(ctx, host.Netdev)
		c.mu.Lock()
		if statsErr != nil || counters == nil {
			h.Counters = map[string]uint64{}
			h.CounterDelta = map[string]uint64{}
		} else {
			h.Counters = copyCounters(counters)
			h.CounterDelta = delta(h.Counters, c.previousNic[host.Netdev])
			c.previousNic[host.Netdev] = copyCounters(h.Counters)
		}
		c.mu.Unlock()
		out.HostPorts = append(out.HostPorts, h)
	}
	ids, err := c.dcmi.DeviceList()
	if err != nil {
		out.Collection["ports"] = CollectionState{Error: err.Error()}
		return out, nil
	}
	if len(ids) == 0 && c.spec != nil && c.spec.HRN5Count > 0 {
		out.Collection["ports"] = CollectionState{Error: "DCMI enumerated 0 devices"}
		return out, nil
	}
	out.Devices = make([]DeviceSnapshot, len(ids))
	devicePorts := make([][]PortSnapshot, len(ids))
	var wg sync.WaitGroup
	var mu sync.Mutex
	speedSuccess := true
	speedAttempted := false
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
					speedAttempted = true
					if err != nil {
						speedSuccess = false
					}
					mu.Unlock()
					if err == nil {
						snap.SpeedGbps = speed.SpeedGbps
						snap.CapWidth = speed.CapWidth
						snap.Width = speed.Width
						snap.SpeedStatus = speed.Status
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
	out.Collection["ports"] = collectionState(len(out.Devices), countDevices(out.Devices, func(d DeviceSnapshot) bool { return !d.PortListOK }), "port enumeration failed")
	out.Collection["link"] = collectionState(len(out.Devices), countDevices(out.Devices, func(d DeviceSnapshot) bool { return !d.DevInfoOK }), "dev_info read failed")
	if speedAttempted {
		out.Collection["speed"] = CollectionState{Success: speedSuccess, LastSuccess: time.Now()}
	}
	return out, nil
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
	for i := range out.HostPorts {
		h := &out.HostPorts[i]
		counters, err := c.stats.Stats(ctx, h.Netdev)
		c.mu.Lock()
		if err == nil && counters != nil {
			h.Counters = copyCounters(counters)
			h.CounterDelta = delta(h.Counters, c.previousNic[h.Netdev])
			c.previousNic[h.Netdev] = copyCounters(h.Counters)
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
		}(i, p, key)
	}
	wg.Wait()
	out.Time = time.Now()
	return out, nil
}

// collectionState marks a collection source failed only when every enumerated
// device failed it; a single-device failure stays visible in DeviceSnapshot.
func collectionState(total, failed int, prefix string) CollectionState {
	if total > 0 && failed >= total {
		return CollectionState{Error: fmt.Sprintf("%s on %d/%d devices", prefix, failed, total)}
	}
	return CollectionState{Success: true, LastSuccess: time.Now()}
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
