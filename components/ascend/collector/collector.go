package collector

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/scitix/sichek/components/ascend/config"
	"github.com/scitix/sichek/pkg/ascend/dcmi"
)

type Sysfs interface{ DavinciCount() int }
type Collector struct {
	dcmi        dcmi.Interface
	sysfs       Sysfs
	spec        *config.AscendSpec
	mu          sync.Mutex
	inFlight    bool
	last        *Snapshot
	staleRounds int
}

func New(d dcmi.Interface, s Sysfs, spec *config.AscendSpec) *Collector {
	return &Collector{dcmi: d, sysfs: s, spec: spec}
}
func (c *Collector) Collect(ctx context.Context) (*Snapshot, error) {
	c.mu.Lock()
	if c.inFlight {
		if c.last == nil {
			c.mu.Unlock()
			return nil, fmt.Errorf("ascend collection already in flight")
		}
		out := clone(c.last)
		out.Stale = true
		c.staleRounds++
		c.mu.Unlock()
		return out, nil
	}
	c.inFlight = true
	c.mu.Unlock()
	defer func() { c.mu.Lock(); c.inFlight = false; c.mu.Unlock() }()
	out, err := c.collectOnce(ctx)
	c.mu.Lock()
	if err == nil {
		c.last = clone(out)
		c.staleRounds = 0
	} else if c.last != nil {
		fallback := clone(c.last)
		fallback.Stale = true
		out = fallback
	}
	c.mu.Unlock()
	return out, err
}
func (c *Collector) collectOnce(ctx context.Context) (*Snapshot, error) {
	out := &Snapshot{Time: time.Now(), ExpectedCount: c.spec.DeviceCount, Collection: map[string]CollectionState{}}
	if err := c.dcmi.Init(); err != nil {
		return out, err
	}
	ids, err := c.dcmi.DeviceList()
	if err != nil {
		out.Collection["inventory"] = CollectionState{Error: err.Error()}
		return out, nil
	}
	out.DeviceCount = len(ids)
	out.Collection["inventory"] = CollectionState{Success: true, LastSuccess: time.Now()}
	if len(ids) < c.spec.DeviceCount && c.sysfs != nil && c.sysfs.DavinciCount() < c.spec.DeviceCount {
		out.DeviceLostEvidence = true
	}
	out.Devices = make([]DeviceSnapshot, len(ids))
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Add(1)
		go func(i, id int) { defer wg.Done(); out.Devices[i] = c.collectDevice(ctx, id) }(i, id)
	}
	wg.Wait()
	out.Collection["health"] = CollectionState{Success: true, LastSuccess: time.Now()}
	return out, nil
}
func (c *Collector) collectDevice(ctx context.Context, id int) DeviceSnapshot {
	d := DeviceSnapshot{ID: id}
	if v, err := c.dcmi.Health(id); err == nil {
		d.Health = v
	} else {
		d.Errors = append(d.Errors, FieldError{"health", err.Error()})
	}
	if v, err := c.dcmi.Temperature(id); err == nil {
		d.Temperature = &v
	} else {
		d.Errors = append(d.Errors, FieldError{"temperature", err.Error()})
	}
	if v, err := c.dcmi.Power(id); err == nil {
		d.Power = &v
	} else {
		d.Errors = append(d.Errors, FieldError{"power", err.Error()})
	}
	if v, err := c.dcmi.Voltage(id); err == nil {
		d.Voltage = &v
	} else {
		d.Errors = append(d.Errors, FieldError{"voltage", err.Error()})
	}
	if v, err := c.dcmi.HBM(id); err == nil {
		d.HBM = &dcmiHBM{v.MemorySize, v.MemoryUsage, v.Temperature, v.BandwidthUtilRate}
	} else {
		d.Errors = append(d.Errors, FieldError{"hbm", err.Error()})
	}
	if v, err := c.dcmi.ECC(id); err == nil {
		d.ECC = &dcmiECC{v.Enabled, v.SingleBit, v.DoubleBit, v.TotalSingleBit, v.TotalDoubleBit, v.SingleBitIsolatedPages, v.DoubleBitIsolatedPages}
	} else {
		d.Errors = append(d.Errors, FieldError{"ecc", err.Error()})
	}
	if v, err := c.dcmi.BootStatus(id); err == nil {
		d.BootStatus = &v
	} else {
		d.Errors = append(d.Errors, FieldError{"boot_status", err.Error()})
	}
	if codes, err := c.dcmi.ErrorCodes(id); err == nil {
		d.FaultCodes = make([]FaultCode, 0, len(codes))
		for _, code := range codes {
			desc, _ := c.dcmi.ErrorInfo(id, code)
			d.FaultCodes = append(d.FaultCodes, FaultCode{code, desc})
		}
	} else {
		d.Errors = append(d.Errors, FieldError{"fault_codes", err.Error()})
	}
	return d
}
func clone(in *Snapshot) *Snapshot {
	if in == nil {
		return nil
	}
	out := *in
	out.Devices = append([]DeviceSnapshot(nil), in.Devices...)
	out.Collection = map[string]CollectionState{}
	for k, v := range in.Collection {
		out.Collection[k] = v
	}
	return &out
}
