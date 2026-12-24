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
	dcmi      dcmi.Interface
	hccn      hccn.Runner
	sysfs     Sysfs
	stats     StatsReader
	spec      *config.UbnetSpec
	mu        sync.Mutex
	inFlight  bool
	last      *Snapshot
	previous  map[PortKey]map[string]uint64
	round     int
	slowEvery int
}

func New(d dcmi.Interface, h hccn.Runner, s Sysfs, stats StatsReader, spec *config.UbnetSpec) *Collector {
	if stats == nil {
		stats = ethtoolStats{}
	}
	return &Collector{dcmi: d, hccn: h, sysfs: s, stats: stats, spec: spec, previous: map[PortKey]map[string]uint64{}, slowEvery: 10, round: 9}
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
		c.last = clone(out)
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
		h.Counters, _ = c.stats.Stats(ctx, host.Netdev)
		out.HostPorts = append(out.HostPorts, h)
	}
	ids, err := c.dcmi.DeviceList()
	if err != nil {
		out.Collection["ports"] = CollectionState{Error: err.Error()}
		return out, nil
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	speedSuccess := true
	speedAttempted := false
	for _, id := range ids {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			ports, _ := c.dcmi.PortList(id)
			dev, _ := c.hccn.DevInfo(ctx, id)
			for _, p := range ports {
				if p.Mode != 0 {
					continue
				}
				stats, statsErr := c.dcmi.PortPktStats(id, p.UDie, p.Port)
				snap := PortSnapshot{Key: PortKey{id, p.UDie, p.Port}, Mode: p.Mode, Counters: map[string]uint64{"crc_error_sum": stats.CRCErrorSum, "core_mib_rxpfcpkts": stats.CoreMIBRxPFCPkts, "rxdma_icrc_err_cnt_queue_0": stats.RXDMAICRCErrQueue0}}
				if statsErr != nil {
					snap.Counters = map[string]uint64{}
				}
				for _, link := range dev.Ports {
					if link.UDie == p.UDie && link.Port == p.Port {
						snap.LinkStatus = link.LinkStatus
						snap.SpeedAbilityGbps = link.SpeedAbilityGbps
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
				c.mu.Lock()
				prev := c.previous[snap.Key]
				snap.CounterDelta = delta(snap.Counters, prev)
				c.previous[snap.Key] = copyCounters(snap.Counters)
				c.mu.Unlock()
				mu.Lock()
				out.Ports = append(out.Ports, snap)
				mu.Unlock()
			}
		}(id)
	}
	wg.Wait()
	out.Collection["ports"] = CollectionState{Success: true, LastSuccess: time.Now()}
	if speedAttempted {
		out.Collection["speed"] = CollectionState{Success: speedSuccess, LastSuccess: time.Now()}
	}
	return out, nil
}
func delta(now, prev map[string]uint64) map[string]uint64 {
	out := map[string]uint64{}
	for k, v := range now {
		if old, ok := prev[k]; ok && v >= old {
			out[k] = v - old
		} else if !ok {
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
	out.Ports = append([]PortSnapshot(nil), in.Ports...)
	out.HostPorts = append([]HostPortSnapshot(nil), in.HostPorts...)
	out.Collection = map[string]CollectionState{}
	for k, v := range in.Collection {
		out.Collection[k] = v
	}
	return &out
}
