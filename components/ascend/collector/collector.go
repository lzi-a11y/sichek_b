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
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/scitix/sichek/components/ascend/config"
	"github.com/scitix/sichek/pkg/ascend/dcmi"
)

type Sysfs interface{ DavinciCount() (int, error) }
type Collector struct {
	dcmi        dcmi.Interface
	sysfs       Sysfs
	spec        *config.AscendSpec
	mu          sync.Mutex
	inFlight    bool
	last        *Snapshot
	staleRounds int
	previousECC map[int]dcmi.ECCInfo
}

func New(d dcmi.Interface, s Sysfs, spec *config.AscendSpec) *Collector {
	return &Collector{dcmi: d, sysfs: s, spec: spec, previousECC: map[int]dcmi.ECCInfo{}}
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
		out.StaleRounds = c.staleRounds
		c.mu.Unlock()
		return out, nil
	}
	c.inFlight = true
	c.mu.Unlock()
	defer func() { c.mu.Lock(); c.inFlight = false; c.mu.Unlock() }()
	out, err := c.collectOnce(ctx)
	c.mu.Lock()
	if err == nil {
		out.StaleRounds = 0
		c.last = clone(out)
		c.staleRounds = 0
	}
	c.mu.Unlock()
	// collectOnce only errors when the collector has no DCMI interface, which
	// HealthCheck reports as a Critical collection failure.
	return out, err
}

// Resample re-reads only the ECC counters of the already-collected devices and
// recomputes their deltas against the baseline stored by Collect. It is used
// by one-shot mode to get a non-zero delta window without repeating the slow
// DCMI calls (health, telemetry, versions). Devices[i].Errors and Collection
// keep the first round's state; only ECC and its delta are refreshed, and Time
// advances only when at least one device's ECC read succeeded. A resample does
// not advance the collection round and keeps the same in-flight guard as
// Collect: when a round is in flight the last snapshot is returned unchanged.
func (c *Collector) Resample(ctx context.Context) (*Snapshot, error) {
	c.mu.Lock()
	if c.last == nil {
		c.mu.Unlock()
		return nil, fmt.Errorf("ascend resample: no baseline snapshot")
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
	previous := make(map[int]ECCDelta, len(out.ECCDelta))
	for _, d := range out.ECCDelta {
		previous[d.Device] = d
	}
	newDeltas := make([]ECCDelta, len(out.Devices))
	succeeded := make([]bool, len(out.Devices))
	var wg sync.WaitGroup
	for i, dev := range out.Devices {
		wg.Add(1)
		go func(i, id int) {
			defer wg.Done()
			v, err := c.dcmi.ECC(id)
			if err != nil {
				if d, ok := previous[id]; ok {
					newDeltas[i] = d
				} else {
					newDeltas[i] = ECCDelta{Device: id, Baseline: true}
				}
				return
			}
			ecc := dcmiECC{v.Enabled, v.SingleBit, v.DoubleBit, v.TotalSingleBit, v.TotalDoubleBit, v.SingleBitIsolatedPages, v.DoubleBitIsolatedPages}
			out.Devices[i].ECC = &ecc
			newDeltas[i] = *c.updateECCDelta(id, v)
			succeeded[i] = true
		}(i, dev.ID)
	}
	wg.Wait()
	out.ECCDelta = newDeltas
	for _, ok := range succeeded {
		if ok {
			out.Time = time.Now()
			break
		}
	}
	return out, nil
}
func (c *Collector) collectOnce(ctx context.Context) (*Snapshot, error) {
	out := &Snapshot{Time: time.Now(), ExpectedCount: c.spec.DeviceCount, Collection: map[string]CollectionState{}}
	if c.dcmi == nil {
		return out, fmt.Errorf("dcmi interface is nil")
	}
	if v, err := c.dcmi.Versions(); err != nil {
		out.VersionErrors = append(out.VersionErrors, FieldError{"driver_version", err.Error()})
	} else {
		// Belt-and-braces trim: the binding trims already, but a NUL-padded
		// version string must never reach the software version checker.
		out.DCMIVersion = trimVersion(v.DCMI)
		out.DriverVersion = trimVersion(v.Driver)
	}
	// get_driver_health is one cheap process-wide call per round, report-only
	// (design §5.1); a failure is not a collection failure.
	if v, err := c.dcmi.DriverHealth(); err == nil {
		out.DriverHealth = &v
	}
	ids, err := c.dcmi.DeviceList()
	if err != nil {
		out.Collection["inventory"] = CollectionState{Error: err.Error()}
		return out, nil
	}
	out.DeviceCount = len(ids)
	// The IMU firmware is per card, not per device, but reading it needs an
	// enumerated id: use the first device actually present. With no devices
	// there is nothing to ask (the empty inventory is already reported).
	if len(ids) > 0 {
		if fw, err := c.dcmi.ComponentVersion(ids[0], dcmi.ComponentTypeIMU); err != nil {
			out.VersionErrors = append(out.VersionErrors, FieldError{"firmware_version", err.Error()})
		} else if fw = trimVersion(fw); fw == "" {
			out.VersionErrors = append(out.VersionErrors, FieldError{"firmware_version", "empty IMU firmware version"})
		} else {
			out.Firmware = &fw
		}
	}
	if len(ids) == 0 && c.spec.DeviceCount > 0 {
		out.Collection["inventory"] = CollectionState{Error: fmt.Sprintf("DCMI enumerated 0 of %d expected devices", c.spec.DeviceCount)}
	} else {
		out.Collection["inventory"] = CollectionState{Success: true, LastSuccess: time.Now()}
	}
	if len(ids) < c.spec.DeviceCount && c.sysfs != nil {
		// Only positive evidence counts: sysfs must be readable AND show fewer
		// cards than expected. An unreadable sysfs is not evidence of a drop.
		if n, err := c.sysfs.DavinciCount(); err == nil && n < c.spec.DeviceCount {
			out.DeviceLostEvidence = true
		}
	}
	out.Devices = make([]DeviceSnapshot, len(ids))
	deltas := make([]*ECCDelta, len(ids))
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Add(1)
		go func(i, id int) {
			defer wg.Done()
			out.Devices[i], deltas[i] = c.collectDevice(ctx, id)
		}(i, id)
	}
	wg.Wait()
	for _, d := range deltas {
		if d != nil {
			out.ECCDelta = append(out.ECCDelta, *d)
		}
	}
	now := time.Now()
	markCollection(out.Collection, "health", len(out.Devices), countFieldErrors(out.Devices, "health"), now)
	markCollection(out.Collection, "fault", len(out.Devices), countFieldErrors(out.Devices, "fault_codes"), now)
	markCollection(out.Collection, "ecc", len(out.Devices), countFieldErrors(out.Devices, "ecc"), now)
	telemetryErrors := 0
	for _, d := range out.Devices {
		if hasAnyFieldError(d, "temperature", "power", "voltage", "hbm", "boot_status") {
			telemetryErrors++
		}
	}
	markCollection(out.Collection, "telemetry", len(out.Devices), telemetryErrors, now)
	return out, nil
}

func trimVersion(v string) string {
	return strings.TrimSpace(strings.TrimRight(v, "\x00"))
}

// markCollection records the aggregate state of one DCMI call group. A group
// only counts as failed when every enumerated device failed the call; a
// single-card failure stays visible in DeviceSnapshot.Errors. With zero
// enumerated devices there is nothing to read, so the group stays successful;
// the empty inventory is reported on the inventory entry instead.
func markCollection(m map[string]CollectionState, source string, total, failed int, now time.Time) {
	if total > 0 && failed >= total {
		m[source] = CollectionState{Error: fmt.Sprintf("%s read failed on %d/%d devices", source, failed, total)}
		return
	}
	state := CollectionState{Success: true, LastSuccess: now}
	if total > 0 && failed > 0 {
		state.Partial = true
		state.PartialErrors = failed
	}
	m[source] = state
}
func countFieldErrors(devices []DeviceSnapshot, field string) int {
	n := 0
	for _, d := range devices {
		for _, fe := range d.Errors {
			if fe.Field == field {
				n++
				break
			}
		}
	}
	return n
}
func hasAnyFieldError(d DeviceSnapshot, fields ...string) bool {
	for _, fe := range d.Errors {
		for _, f := range fields {
			if fe.Field == f {
				return true
			}
		}
	}
	return false
}
func (c *Collector) collectDevice(ctx context.Context, id int) (DeviceSnapshot, *ECCDelta) {
	d := DeviceSnapshot{ID: id}
	// Utilization is read concurrently with the other per-device calls: it is
	// report-only, so it must not add to the round's latency.
	var util *dcmiUtil
	var utilErr error
	var utilWG sync.WaitGroup
	utilWG.Add(1)
	go func() {
		defer utilWG.Done()
		if v, err := c.dcmi.MultiUtil(id); err == nil {
			util = &dcmiUtil{v.AIC, v.AIV, v.AICore, v.NPU}
		} else {
			utilErr = err
		}
	}()
	if v, err := c.dcmi.Health(id); err == nil {
		d.Health = v
		d.HealthOK = true
	} else {
		d.Errors = append(d.Errors, FieldError{"health", err.Error()})
		var dcmiErr *dcmi.Error
		if errors.As(err, &dcmiErr) && dcmiErr.Code == -8012 {
			d.FaultCodes = append(d.FaultCodes, FaultCode{Code: 0x40F84E00, Description: "device not ready (-8012)"})
		}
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
	var eccDelta *ECCDelta
	if v, err := c.dcmi.ECC(id); err == nil {
		d.ECC = &dcmiECC{v.Enabled, v.SingleBit, v.DoubleBit, v.TotalSingleBit, v.TotalDoubleBit, v.SingleBitIsolatedPages, v.DoubleBitIsolatedPages}
		eccDelta = c.updateECCDelta(id, v)
	} else {
		d.Errors = append(d.Errors, FieldError{"ecc", err.Error()})
	}
	if v, err := c.dcmi.BootStatus(id); err == nil {
		d.BootStatus = &v
	} else {
		d.Errors = append(d.Errors, FieldError{"boot_status", err.Error()})
	}
	if codes, err := c.dcmi.ErrorCodes(id); err == nil {
		for _, code := range codes {
			desc, _ := c.dcmi.ErrorInfo(id, code)
			d.FaultCodes = append(d.FaultCodes, FaultCode{code, desc})
		}
	} else {
		d.Errors = append(d.Errors, FieldError{"fault_codes", err.Error()})
	}
	utilWG.Wait()
	d.Utilization = util
	if utilErr != nil {
		d.Errors = append(d.Errors, FieldError{"utilization", utilErr.Error()})
	}
	return d, eccDelta
}

// updateECCDelta compares the current per-device ECC counters against the
// previous round's sample. The first sample for a device is a baseline. Deltas
// are computed per counter: one counter that decreased (device reset, driver
// restart) re-baselines only itself and yields delta 0, so a real increase in
// another counter is still reported.
func (c *Collector) updateECCDelta(id int, cur dcmi.ECCInfo) *ECCDelta {
	c.mu.Lock()
	prev, ok := c.previousECC[id]
	c.previousECC[id] = cur
	c.mu.Unlock()
	if !ok {
		return &ECCDelta{Device: id, Baseline: true}
	}
	return &ECCDelta{
		Device:                      id,
		TotalSingleBitDelta:         nonNegativeDelta(int64(cur.TotalSingleBit), int64(prev.TotalSingleBit)),
		TotalDoubleBitDelta:         nonNegativeDelta(int64(cur.TotalDoubleBit), int64(prev.TotalDoubleBit)),
		DoubleBitIsolatedPagesDelta: nonNegativeDelta(int64(cur.DoubleBitIsolatedPages), int64(prev.DoubleBitIsolatedPages)),
	}
}

func nonNegativeDelta(cur, prev int64) int64 {
	if cur < prev {
		return 0
	}
	return cur - prev
}
func clone(in *Snapshot) *Snapshot {
	if in == nil {
		return nil
	}
	out := *in
	out.Devices = append([]DeviceSnapshot(nil), in.Devices...)
	out.ECCDelta = append([]ECCDelta(nil), in.ECCDelta...)
	out.VersionErrors = append([]FieldError(nil), in.VersionErrors...)
	out.Collection = map[string]CollectionState{}
	for k, v := range in.Collection {
		out.Collection[k] = v
	}
	return &out
}
