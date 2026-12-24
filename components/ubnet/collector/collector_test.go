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
	"sync"
	"sync/atomic"
	"testing"

	"github.com/scitix/sichek/components/ubnet/config"
	"github.com/scitix/sichek/pkg/ascend/dcmi"
	"github.com/scitix/sichek/pkg/ascend/ethtool"
	"github.com/scitix/sichek/pkg/ascend/hccn"
	"github.com/scitix/sichek/pkg/ascend/sysfs"
	"github.com/stretchr/testify/require"
)

func TestCollectorFiltersModeTwoAndCollectsPortStats(t *testing.T) {
	m := &dcmi.Mock{IDs: []int{0}, PortsByID: map[int][]dcmi.PortInfo{0: {{Mode: 0, UDie: 1, Port: 0}, {Mode: 2, UDie: 1, Port: 8}}}, StatsByKey: map[string]dcmi.PortPktStats{"0/1/0": {CRCErrorSum: 10}}}
	runner := fakeHCCN{dev: map[int]hccn.DevInfo{0: {Device: 0, Ports: []hccn.LinkInfo{{Device: 0, UDie: 1, Port: 0, LinkStatus: "UP", SpeedAbilityGbps: 400}}}}}
	c := New(m, runner, fakeSysfs{ports: []sysfs.Port{{Name: "hrn5_0", State: "4: ACTIVE", PhysState: "5: LinkUp", Rate: "400 Gb/sec", Netdev: "ens0f0"}}}, fakeStats{}, &config.UbnetSpec{HRN5Count: 1, PortsPerDevice: 1}, 10)
	got, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.Len(t, got.Ports, 1)
	require.Equal(t, uint64(10), got.Ports[0].Counters["crc_error_sum"])
}

type fakeHCCN struct{ dev map[int]hccn.DevInfo }

func (f fakeHCCN) DevInfo(_ context.Context, id int) (hccn.DevInfo, error) { return f.dev[id], nil }
func (f fakeHCCN) Speed(_ context.Context, id, udie, port int) (hccn.SpeedInfo, error) {
	return hccn.SpeedInfo{Device: id, UDie: udie, Port: port, SpeedGbps: 400, CapWidth: 4, Width: 4, Status: "normal"}, nil
}
func (f fakeHCCN) Version(_ context.Context, _ int) (hccn.VersionInfo, error) {
	return hccn.VersionInfo{}, nil
}

type fakeSysfs struct{ ports []sysfs.Port }

func (f fakeSysfs) Ports() ([]sysfs.Port, error)       { return f.ports, nil }
func (f fakeSysfs) DavinciCount() int                  { return len(f.ports) }
func (f fakeSysfs) NetdevState(string) (string, error) { return "up", nil }

type fakeStats struct{}

func (fakeStats) Stats(context.Context, string) (map[string]uint64, error) {
	return map[string]uint64{}, nil
}

func TestCollectorLegacyFallbackCountersAndCounterDelta(t *testing.T) {
	m := &dcmi.Mock{IDs: []int{0}, PortsByID: map[int][]dcmi.PortInfo{0: {{Mode: 0, UDie: 1, Port: 0}}}, StatsByKey: map[string]dcmi.PortPktStats{"0/1/0": {CRCErrorSum: 10}}}
	runner := fakeHCCN{dev: map[int]hccn.DevInfo{0: {Device: 0, Ports: []hccn.LinkInfo{{Device: 0, UDie: 1, Port: 0, LinkStatus: "UP"}}}}}
	c := New(m, runner, fakeSysfs{}, fakeStats{}, &config.UbnetSpec{HRN5Count: 1, PortsPerDevice: 1}, 10)
	first, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.Equal(t, uint64(0), first.Ports[0].CounterDelta["crc_error_sum"])
	m.StatsCountersByKey = map[string]map[string]uint64{"0/1/0": {"crc_error_sum": 15, "route_err_cnt_rx": 3}}
	second, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.Equal(t, uint64(15), second.Ports[0].Counters["crc_error_sum"])
	require.Equal(t, uint64(5), second.Ports[0].CounterDelta["crc_error_sum"])
	require.Equal(t, uint64(0), second.Ports[0].CounterDelta["route_err_cnt_rx"])
}

func TestCollectorDevInfoFailureIsCollectionErrorOnlyWhenAllFail(t *testing.T) {
	m := &dcmi.Mock{IDs: []int{0, 1}, PortsByID: map[int][]dcmi.PortInfo{0: {{Mode: 0, UDie: 0, Port: 0}}, 1: {{Mode: 0, UDie: 0, Port: 0}}}}
	runner := errorHCCN{devErr: map[int]error{0: errors.New("dev info failed"), 1: errors.New("dev info failed")}}
	c := New(m, runner, fakeSysfs{}, fakeStats{}, &config.UbnetSpec{HRN5Count: 1}, 10)
	got, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.False(t, got.Collection["link"].Success)
	require.Contains(t, got.Collection["link"].Error, "2/2")
	require.True(t, got.Collection["ports"].Success)
	for _, d := range got.Devices {
		require.False(t, d.DevInfoOK)
	}
	for _, p := range got.Ports {
		require.Empty(t, p.LinkStatus)
	}

	runnerOne := errorHCCN{devErr: map[int]error{0: errors.New("dev info failed")}}
	c2 := New(m, runnerOne, fakeSysfs{}, fakeStats{}, &config.UbnetSpec{HRN5Count: 1}, 10)
	got2, err := c2.Collect(context.Background())
	require.NoError(t, err)
	require.True(t, got2.Collection["link"].Success)
}

func TestCollectorZeroDeviceListIsCollectionError(t *testing.T) {
	m := &dcmi.Mock{}
	c := New(m, fakeHCCN{}, fakeSysfs{}, fakeStats{}, &config.UbnetSpec{HRN5Count: 8}, 10)
	got, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.False(t, got.Collection["ports"].Success)
	require.Equal(t, "DCMI enumerated 0 devices", got.Collection["ports"].Error)
}

func TestCollectorStaleRoundsCountedOnReturnedSnapshot(t *testing.T) {
	m := &dcmi.Mock{IDs: []int{0}, PortsByID: map[int][]dcmi.PortInfo{0: {{Mode: 0}}}}
	c := New(m, fakeHCCN{}, fakeSysfs{}, fakeStats{}, &config.UbnetSpec{HRN5Count: 1}, 10)
	first, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.Equal(t, 0, first.StaleRounds)

	c.mu.Lock()
	c.inFlight = true
	c.mu.Unlock()
	for i := 1; i <= 2; i++ {
		stale, err := c.Collect(context.Background())
		require.NoError(t, err)
		require.True(t, stale.Stale)
		require.Equal(t, i, stale.StaleRounds)
	}
	c.mu.Lock()
	c.inFlight = false
	c.mu.Unlock()
	fresh, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.False(t, fresh.Stale)
	require.Equal(t, 0, fresh.StaleRounds)
}

func TestCollectorHostCounterDelta(t *testing.T) {
	m := &dcmi.Mock{}
	stats := &mutableStats{values: map[string]uint64{"rx_crc_errors": 4}}
	c := New(m, fakeHCCN{}, fakeSysfs{ports: []sysfs.Port{{Name: "hrn5_0", Netdev: "ens0f0"}}}, stats, &config.UbnetSpec{}, 10)
	first, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.Equal(t, uint64(0), first.HostPorts[0].CounterDelta["rx_crc_errors"])
	stats.values["rx_crc_errors"] = 7
	second, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.Equal(t, uint64(3), second.HostPorts[0].CounterDelta["rx_crc_errors"])
	stats.err = errors.New("ethtool failed")
	third, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.NotNil(t, third.HostPorts[0].Counters)
	require.Len(t, third.HostPorts[0].Counters, 0)
	require.Equal(t, 0, third.StaleRounds)
}

type mutableStats struct {
	values map[string]uint64
	err    error
}

func (m *mutableStats) Stats(context.Context, string) (map[string]uint64, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.values, nil
}

type errorHCCN struct{ devErr map[int]error }

func (e errorHCCN) DevInfo(_ context.Context, id int) (hccn.DevInfo, error) {
	if err, ok := e.devErr[id]; ok {
		return hccn.DevInfo{}, err
	}
	return hccn.DevInfo{Device: id}, nil
}
func (e errorHCCN) Speed(_ context.Context, id, udie, port int) (hccn.SpeedInfo, error) {
	return hccn.SpeedInfo{}, nil
}
func (e errorHCCN) Version(_ context.Context, _ int) (hccn.VersionInfo, error) {
	return hccn.VersionInfo{}, nil
}

// countingHCCN counts calls atomically: DevInfo and Speed run from per-device
// goroutines, so plain ints would race as soon as a test uses several devices.
type countingHCCN struct {
	devCalls   atomic.Int64
	speedCalls atomic.Int64
}

func (f *countingHCCN) DevInfo(_ context.Context, id int) (hccn.DevInfo, error) {
	f.devCalls.Add(1)
	return hccn.DevInfo{Device: id, Ports: []hccn.LinkInfo{{Device: id, UDie: 1, Port: 0, LinkStatus: "UP", SpeedAbilityGbps: 400}}}, nil
}
func (f *countingHCCN) Speed(_ context.Context, id, udie, port int) (hccn.SpeedInfo, error) {
	f.speedCalls.Add(1)
	return hccn.SpeedInfo{Device: id, UDie: udie, Port: port, SpeedGbps: 400, CapWidth: 4, Width: 4, Status: "normal"}, nil
}
func (f *countingHCCN) Version(context.Context, int) (hccn.VersionInfo, error) {
	return hccn.VersionInfo{}, nil
}

func TestSpeedSweepCadence(t *testing.T) {
	for _, tc := range []struct {
		name      string
		slowEvery int
		wantRuns  []int // 1-indexed rounds where speed must run
	}{
		{"every second round, first included", 2, []int{1, 3, 5}},
		{"every round", 1, []int{1, 2, 3, 4, 5}},
		{"every third round, first included", 3, []int{1, 4}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &dcmi.Mock{IDs: []int{0}, PortsByID: map[int][]dcmi.PortInfo{0: {{Mode: 0, UDie: 1, Port: 0}}}}
			runner := &countingHCCN{}
			c := New(m, runner, fakeSysfs{}, fakeStats{}, &config.UbnetSpec{HRN5Count: 1}, tc.slowEvery)
			want := map[int]bool{}
			for _, r := range tc.wantRuns {
				want[r] = true
			}
			seen := 0
			for round := 1; round <= 5; round++ {
				before := runner.speedCalls.Load()
				_, err := c.Collect(context.Background())
				require.NoError(t, err)
				if runner.speedCalls.Load() > before {
					require.True(t, want[round], "speed ran on unexpected round %d", round)
					seen++
				} else {
					require.False(t, want[round], "speed did not run on round %d", round)
				}
			}
			require.Equal(t, len(tc.wantRuns), seen)
		})
	}
}

func TestResampleOnlyReadsCountersAndComputesDelta(t *testing.T) {
	m := &dcmi.Mock{IDs: []int{0}, PortsByID: map[int][]dcmi.PortInfo{0: {{Mode: 0, UDie: 1, Port: 0}}}, StatsByKey: map[string]dcmi.PortPktStats{"0/1/0": {CRCErrorSum: 10}}}
	runner := &countingHCCN{}
	stats := &mutableStats{values: map[string]uint64{"rx_crc_errors": 4}}
	c := New(m, runner, fakeSysfs{ports: []sysfs.Port{{Name: "hrn5_0", State: "4: ACTIVE", PhysState: "5: LinkUp", Netdev: "ens0f0"}}}, stats, &config.UbnetSpec{HRN5Count: 1, PortsPerDevice: 1}, 1)
	first, err := c.Collect(context.Background())
	require.NoError(t, err)
	devCalls, speedCalls := runner.devCalls.Load(), runner.speedCalls.Load()
	firstRound := c.round

	m.StatsByKey["0/1/0"] = dcmi.PortPktStats{CRCErrorSum: 17}
	stats.values = map[string]uint64{"rx_crc_errors": 9}
	second, err := c.Resample(context.Background())
	require.NoError(t, err)
	require.Equal(t, devCalls, runner.devCalls.Load())
	require.Equal(t, speedCalls, runner.speedCalls.Load())
	require.Equal(t, firstRound, c.round)
	require.Equal(t, uint64(17), second.Ports[0].Counters["crc_error_sum"])
	require.Equal(t, uint64(7), second.Ports[0].CounterDelta["crc_error_sum"])
	require.Equal(t, uint64(9), second.HostPorts[0].Counters["rx_crc_errors"])
	require.Equal(t, uint64(5), second.HostPorts[0].CounterDelta["rx_crc_errors"])
	require.Equal(t, "UP", second.Ports[0].LinkStatus)
	require.Equal(t, 400, second.Ports[0].SpeedGbps)
	require.False(t, second.Time.Before(first.Time))
}

func TestResampleReadFailureKeepsPreviousDeltaAndBaseline(t *testing.T) {
	m := &failingPortDCMI{Mock: &dcmi.Mock{IDs: []int{0}, PortsByID: map[int][]dcmi.PortInfo{0: {{Mode: 0, UDie: 1, Port: 0}}}, StatsByKey: map[string]dcmi.PortPktStats{"0/1/0": {CRCErrorSum: 0}}}}
	stats := &mutableStats{values: map[string]uint64{"rx_crc_errors": 0}}
	runner := &countingHCCN{}
	c := New(m, runner, fakeSysfs{ports: []sysfs.Port{{Name: "hrn5_0", Netdev: "ens0f0"}}}, stats, &config.UbnetSpec{HRN5Count: 1}, 10)
	_, err := c.Collect(context.Background())
	require.NoError(t, err)

	// Second sample: delta 5 for both port and host counters.
	m.StatsByKey["0/1/0"] = dcmi.PortPktStats{CRCErrorSum: 5}
	stats.values = map[string]uint64{"rx_crc_errors": 5}
	second, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.Equal(t, uint64(5), second.Ports[0].CounterDelta["crc_error_sum"])
	require.Equal(t, uint64(5), second.HostPorts[0].CounterDelta["rx_crc_errors"])

	// Resample with both re-reads failing: counters and deltas stay at the
	// previously observed values; the stored baseline is not disturbed.
	m.fail = true
	stats.err = errors.New("ethtool failed")
	resampled, err := c.Resample(context.Background())
	require.NoError(t, err)
	require.Len(t, resampled.Ports, 1)
	require.Equal(t, uint64(5), resampled.Ports[0].Counters["crc_error_sum"])
	require.Equal(t, uint64(5), resampled.Ports[0].CounterDelta["crc_error_sum"])
	require.Len(t, resampled.HostPorts, 1)
	require.Equal(t, uint64(5), resampled.HostPorts[0].Counters["rx_crc_errors"])
	require.Equal(t, uint64(5), resampled.HostPorts[0].CounterDelta["rx_crc_errors"])

	// Next successful Collect computes against the last successful sample
	// (5 -> 12 gives 7, not 12 and not 2).
	m.fail = false
	m.StatsByKey["0/1/0"] = dcmi.PortPktStats{CRCErrorSum: 12}
	stats.err = nil
	stats.values = map[string]uint64{"rx_crc_errors": 12}
	third, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.Equal(t, uint64(12), third.Ports[0].Counters["crc_error_sum"])
	require.Equal(t, uint64(7), third.Ports[0].CounterDelta["crc_error_sum"])
	require.Equal(t, uint64(12), third.HostPorts[0].Counters["rx_crc_errors"])
	require.Equal(t, uint64(7), third.HostPorts[0].CounterDelta["rx_crc_errors"])
	require.Equal(t, 0, third.StaleRounds)
}

func TestResampleWhenInFlightReturnsUnchangedSnapshot(t *testing.T) {
	m := &dcmi.Mock{IDs: []int{0}, PortsByID: map[int][]dcmi.PortInfo{0: {{Mode: 0}}}}
	c := New(m, fakeHCCN{}, fakeSysfs{ports: []sysfs.Port{{Name: "hrn5_0"}}}, fakeStats{}, &config.UbnetSpec{HRN5Count: 1}, 10)
	first, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.Equal(t, 0, first.StaleRounds)
	c.mu.Lock()
	c.inFlight = true
	c.mu.Unlock()
	got, err := c.Resample(context.Background())
	require.NoError(t, err)
	require.False(t, got.Stale)
	require.Equal(t, 0, got.StaleRounds)
	c.mu.Lock()
	require.Equal(t, 0, c.staleRounds)
	c.inFlight = false
	c.mu.Unlock()
	fresh, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.False(t, fresh.Stale)
	require.Equal(t, 0, fresh.StaleRounds)
}

func TestResampleWithoutBaselineReturnsError(t *testing.T) {
	m := &dcmi.Mock{IDs: []int{0}, PortsByID: map[int][]dcmi.PortInfo{0: {{Mode: 0}}}}
	c := New(m, fakeHCCN{}, fakeSysfs{}, fakeStats{}, &config.UbnetSpec{HRN5Count: 1}, 10)
	got, err := c.Resample(context.Background())
	require.Error(t, err)
	require.Nil(t, got)
	require.Contains(t, err.Error(), "no baseline snapshot")
	// The in-flight guard must not mask the missing baseline either.
	c.mu.Lock()
	c.inFlight = true
	c.mu.Unlock()
	got, err = c.Resample(context.Background())
	require.Error(t, err)
	require.Nil(t, got)
	require.Contains(t, err.Error(), "no baseline snapshot")
}

func TestCloneDeepCopiesCounterMaps(t *testing.T) {
	m := &dcmi.Mock{IDs: []int{0}, PortsByID: map[int][]dcmi.PortInfo{0: {{Mode: 0, UDie: 1, Port: 0}}}, StatsByKey: map[string]dcmi.PortPktStats{"0/1/0": {CRCErrorSum: 10}}}
	stats := &mutableStats{values: map[string]uint64{"rx_crc_errors": 4}}
	c := New(m, fakeHCCN{}, fakeSysfs{ports: []sysfs.Port{{Name: "hrn5_0", Netdev: "ens0f0"}}}, stats, &config.UbnetSpec{HRN5Count: 1}, 10)
	first, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.Equal(t, uint64(10), first.Ports[0].Counters["crc_error_sum"])
	require.Equal(t, uint64(4), first.HostPorts[0].Counters["rx_crc_errors"])

	// Mutating the returned snapshot must not reach the collector's last snapshot.
	first.Ports[0].Counters["crc_error_sum"] = 999
	first.Ports[0].CounterDelta["crc_error_sum"] = 999
	first.HostPorts[0].Counters["rx_crc_errors"] = 999
	first.HostPorts[0].CounterDelta["rx_crc_errors"] = 999

	c.mu.Lock()
	c.inFlight = true
	c.mu.Unlock()
	stale, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.Equal(t, uint64(10), stale.Ports[0].Counters["crc_error_sum"])
	require.NotEqual(t, uint64(999), stale.Ports[0].CounterDelta["crc_error_sum"])
	require.Equal(t, uint64(4), stale.HostPorts[0].Counters["rx_crc_errors"])
	require.NotEqual(t, uint64(999), stale.HostPorts[0].CounterDelta["rx_crc_errors"])
	c.mu.Lock()
	c.inFlight = false
	c.mu.Unlock()
}

type failingPortDCMI struct {
	*dcmi.Mock
	fail bool
}

func (f *failingPortDCMI) PortPktStats(id, udie, port int) (dcmi.PortPktStats, error) {
	if f.fail {
		return dcmi.PortPktStats{}, errors.New("pkt stats unavailable")
	}
	return f.Mock.PortPktStats(id, udie, port)
}

func TestCollectorSingleCardPortListFailureRecordedOnDevice(t *testing.T) {
	m := &dcmi.Mock{
		IDs:       []int{0, 1},
		PortsByID: map[int][]dcmi.PortInfo{0: {{Mode: 0, UDie: 1, Port: 0}}, 1: {{Mode: 0, UDie: 1, Port: 0}}},
		Errors:    map[string]error{"port_list:1": errors.New("port_list failed with DCMI code -1")},
	}
	c := New(m, fakeHCCN{}, fakeSysfs{}, fakeStats{}, &config.UbnetSpec{HRN5Count: 1, PortsPerDevice: 1}, 10)
	got, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.True(t, got.Collection["ports"].Success)
	require.Len(t, got.Devices, 2)
	require.True(t, got.Devices[0].PortListOK)
	require.False(t, got.Devices[1].PortListOK)
	require.Contains(t, got.Devices[1].Errors, "port_list: port_list failed with DCMI code -1")
	require.Equal(t, 1, got.Devices[1].ID)
}

func TestCollectorCounterResetYieldsZeroDelta(t *testing.T) {
	m := &dcmi.Mock{
		IDs:                []int{0},
		PortsByID:          map[int][]dcmi.PortInfo{0: {{Mode: 0, UDie: 1, Port: 0}}},
		StatsCountersByKey: map[string]map[string]uint64{"0/1/0": {"crc_error_sum": 100}},
	}
	stats := &mutableStats{values: map[string]uint64{"rx_crc_errors": 100}}
	c := New(m, fakeHCCN{}, fakeSysfs{ports: []sysfs.Port{{Name: "hrn5_0", Netdev: "ens0f0"}}}, stats, &config.UbnetSpec{HRN5Count: 1}, 10)
	_, err := c.Collect(context.Background())
	require.NoError(t, err)

	// Counters decreased: treated as a reset, delta must be 0.
	m.StatsCountersByKey["0/1/0"] = map[string]uint64{"crc_error_sum": 7}
	stats.values = map[string]uint64{"rx_crc_errors": 7}
	reset, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.Equal(t, uint64(7), reset.Ports[0].Counters["crc_error_sum"])
	require.Equal(t, uint64(0), reset.Ports[0].CounterDelta["crc_error_sum"])
	require.Equal(t, uint64(7), reset.HostPorts[0].Counters["rx_crc_errors"])
	require.Equal(t, uint64(0), reset.HostPorts[0].CounterDelta["rx_crc_errors"])

	// Normal increase from the new baseline.
	m.StatsCountersByKey["0/1/0"] = map[string]uint64{"crc_error_sum": 9}
	stats.values = map[string]uint64{"rx_crc_errors": 9}
	inc, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.Equal(t, uint64(9), inc.Ports[0].Counters["crc_error_sum"])
	require.Equal(t, uint64(2), inc.Ports[0].CounterDelta["crc_error_sum"])
	require.Equal(t, uint64(9), inc.HostPorts[0].Counters["rx_crc_errors"])
	require.Equal(t, uint64(2), inc.HostPorts[0].CounterDelta["rx_crc_errors"])
}

// perNetdevStats serves a different counter set (or error) per netdev.
type perNetdevStats struct {
	values map[string]map[string]uint64
	errs   map[string]error
}

func (p *perNetdevStats) Stats(_ context.Context, netdev string) (map[string]uint64, error) {
	if err, ok := p.errs[netdev]; ok {
		return nil, err
	}
	if v, ok := p.values[netdev]; ok {
		return v, nil
	}
	return map[string]uint64{}, nil
}

// speedHCCN is a fake hccn runner whose speed sweep can be made to fail as a
// whole (err) or on selected ports (portErr, keyed by device/udie/port).
type speedHCCN struct {
	err      error
	portErr  map[[3]int]error
	portInfo map[[3]int]hccn.SpeedInfo
}

func (f *speedHCCN) DevInfo(_ context.Context, id int) (hccn.DevInfo, error) {
	return hccn.DevInfo{Device: id, Ports: []hccn.LinkInfo{{Device: id, UDie: 1, Port: 0, LinkStatus: "UP", SpeedAbilityGbps: 400}}}, nil
}
func (f *speedHCCN) Speed(_ context.Context, id, udie, port int) (hccn.SpeedInfo, error) {
	if err, ok := f.portErr[[3]int{id, udie, port}]; ok && err != nil {
		return hccn.SpeedInfo{}, err
	}
	if f.err != nil {
		return hccn.SpeedInfo{}, f.err
	}
	if info, ok := f.portInfo[[3]int{id, udie, port}]; ok {
		return info, nil
	}
	return hccn.SpeedInfo{Device: id, UDie: udie, Port: port, SpeedGbps: 400, CapWidth: 4, Width: 4, Status: "normal"}, nil
}
func (f *speedHCCN) Version(context.Context, int) (hccn.VersionInfo, error) {
	return hccn.VersionInfo{}, nil
}

func TestParseRateGbps(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want int
		ok   bool
	}{
		{"400 Gb/sec (8X HDR)", 400, true},
		{"400 Gb/sec", 400, true},
		{"200Gb/sec", 200, true},
		{"100 Gb/sec (4X FDR)", 100, true},
		{"400 Gb/s", 400, true},
		{"400 GB/SEC (8X HDR)", 400, true},
		{"  400 Gb/sec (8X HDR)  ", 400, true},
		{"", 0, false},
		{"   ", 0, false},
		{"garbage", 0, false},
		{"Gb/sec", 0, false},
		{"400", 0, false},
		{"400 Mb/sec", 0, false},
		{"1000 Mb/sec (4X FDR)", 0, false},
		{"400 Gb/secs", 0, false},
		{"400.5 Gb/sec", 0, false},
		{"-400 Gb/sec", 0, false},
		{"400 Gb/secX", 0, false},
	} {
		t.Run(tc.in, func(t *testing.T) {
			got, ok := ParseRateGbps(tc.in)
			require.Equal(t, tc.ok, ok)
			require.Equal(t, tc.want, got)
		})
	}
}

func TestCollectorStoresRateGbpsOnHostPort(t *testing.T) {
	m := &dcmi.Mock{}
	sys := fakeSysfs{ports: []sysfs.Port{
		{Name: "hrn5_0", Netdev: "ens0f0", Rate: "400 Gb/sec (8X HDR)"},
		{Name: "hrn5_1", Netdev: "ens0f1", Rate: "garbage"},
	}}
	got, err := New(m, fakeHCCN{}, sys, fakeStats{}, &config.UbnetSpec{}, 10).Collect(context.Background())
	require.NoError(t, err)
	require.Len(t, got.HostPorts, 2)
	require.Equal(t, 400, got.HostPorts[0].RateGbps)
	require.Equal(t, "400 Gb/sec (8X HDR)", got.HostPorts[0].Rate, "the raw rate string is kept")
	require.Equal(t, 0, got.HostPorts[1].RateGbps)
}

func TestCountersSourceFailsOnlyWhenEveryPortFails(t *testing.T) {
	t.Run("all ports fail", func(t *testing.T) {
		m := &dcmi.Mock{
			IDs:       []int{0, 1},
			PortsByID: map[int][]dcmi.PortInfo{0: {{Mode: 0, UDie: 1, Port: 0}}, 1: {{Mode: 0, UDie: 1, Port: 0}}},
			Errors: map[string]error{
				"port_pkt_stats:0/1/0": errors.New("stats unavailable"),
				"port_pkt_stats:1/1/0": errors.New("stats unavailable"),
			},
		}
		got, err := New(m, fakeHCCN{}, fakeSysfs{}, fakeStats{}, &config.UbnetSpec{HRN5Count: 1}, 10).Collect(context.Background())
		require.NoError(t, err)
		require.False(t, got.Collection["counters"].Success)
		require.Equal(t, "port stats read failed on 2/2 ports", got.Collection["counters"].Error)
		require.True(t, got.Collection["ports"].Success)
		require.True(t, got.Collection["link"].Success)
	})
	t.Run("one port fails stays success", func(t *testing.T) {
		m := &dcmi.Mock{
			IDs:       []int{0, 1},
			PortsByID: map[int][]dcmi.PortInfo{0: {{Mode: 0, UDie: 1, Port: 0}}, 1: {{Mode: 0, UDie: 1, Port: 0}}},
			Errors:    map[string]error{"port_pkt_stats:1/1/0": errors.New("stats unavailable")},
		}
		got, err := New(m, fakeHCCN{}, fakeSysfs{}, fakeStats{}, &config.UbnetSpec{HRN5Count: 1}, 10).Collect(context.Background())
		require.NoError(t, err)
		require.True(t, got.Collection["counters"].Success)
		require.False(t, got.Collection["counters"].LastSuccess.IsZero())
	})
	t.Run("no ports at all is not a counters failure", func(t *testing.T) {
		m := &dcmi.Mock{IDs: []int{0}, PortsByID: map[int][]dcmi.PortInfo{0: {{Mode: 2, UDie: 1, Port: 8}}}}
		got, err := New(m, fakeHCCN{}, fakeSysfs{}, fakeStats{}, &config.UbnetSpec{}, 10).Collect(context.Background())
		require.NoError(t, err)
		require.True(t, got.Collection["counters"].Success)
	})
}

func TestNICSourceFailsOnlyWhenEveryReadFails(t *testing.T) {
	sys := fakeSysfs{ports: []sysfs.Port{{Name: "hrn5_0", Netdev: "ens0f0"}, {Name: "hrn5_1", Netdev: "ens0f1"}}}
	t.Run("all reads fail", func(t *testing.T) {
		stats := &perNetdevStats{errs: map[string]error{"ens0f0": errors.New("ethtool failed"), "ens0f1": errors.New("ethtool failed")}}
		got, err := New(&dcmi.Mock{}, fakeHCCN{}, sys, stats, &config.UbnetSpec{}, 10).Collect(context.Background())
		require.NoError(t, err)
		require.False(t, got.Collection["nic"].Success)
		require.Equal(t, "ethtool stats read failed on 2/2 ports", got.Collection["nic"].Error)
		require.True(t, got.Collection["sysfs"].Success)
	})
	t.Run("a nil counter map counts as a failed read", func(t *testing.T) {
		got, err := New(&dcmi.Mock{}, fakeHCCN{}, sys, nilStats{}, &config.UbnetSpec{}, 10).Collect(context.Background())
		require.NoError(t, err)
		require.False(t, got.Collection["nic"].Success)
	})
	t.Run("an empty but non-nil counter map is a successful read", func(t *testing.T) {
		stats := &perNetdevStats{values: map[string]map[string]uint64{"ens0f0": {}, "ens0f1": {}}}
		got, err := New(&dcmi.Mock{}, fakeHCCN{}, sys, stats, &config.UbnetSpec{}, 10).Collect(context.Background())
		require.NoError(t, err)
		require.True(t, got.Collection["nic"].Success)
	})
	t.Run("one read fails stays success", func(t *testing.T) {
		stats := &perNetdevStats{values: map[string]map[string]uint64{"ens0f0": {"rx_crc_errors": 1}}, errs: map[string]error{"ens0f1": errors.New("ethtool failed")}}
		got, err := New(&dcmi.Mock{}, fakeHCCN{}, sys, stats, &config.UbnetSpec{}, 10).Collect(context.Background())
		require.NoError(t, err)
		require.True(t, got.Collection["nic"].Success)
	})
	t.Run("no host ports is not a nic failure", func(t *testing.T) {
		got, err := New(&dcmi.Mock{}, fakeHCCN{}, fakeSysfs{}, fakeStats{}, &config.UbnetSpec{}, 10).Collect(context.Background())
		require.NoError(t, err)
		require.True(t, got.Collection["nic"].Success)
	})
	t.Run("sysfs failure invents no nic source", func(t *testing.T) {
		got, err := New(&dcmi.Mock{}, fakeHCCN{}, failingSysfs{}, fakeStats{}, &config.UbnetSpec{}, 10).Collect(context.Background())
		require.NoError(t, err)
		require.False(t, got.Collection["sysfs"].Success)
		require.NotContains(t, got.Collection, "nic")
		require.NotContains(t, got.Collection, "counters")
	})
}

type nilStats struct{}

func (nilStats) Stats(context.Context, string) (map[string]uint64, error) { return nil, nil }

type failingSysfs struct{ fakeSysfs }

func (failingSysfs) Ports() ([]sysfs.Port, error) { return nil, errors.New("no hrn5 ports found") }

func TestSpeedStateCarriedForwardAcrossNonSlowRounds(t *testing.T) {
	m := &dcmi.Mock{IDs: []int{0}, PortsByID: map[int][]dcmi.PortInfo{0: {{Mode: 0, UDie: 1, Port: 0}}}}
	runner := &speedHCCN{}
	c := New(m, runner, fakeSysfs{}, fakeStats{}, &config.UbnetSpec{HRN5Count: 1}, 2)

	r1, err := c.Collect(context.Background()) // slow round, sweep succeeds
	require.NoError(t, err)
	require.True(t, r1.Collection["speed"].Success)

	r2, err := c.Collect(context.Background()) // non-slow round: state and speed carried forward
	require.NoError(t, err)
	require.True(t, r2.Collection["speed"].Success)
	require.Equal(t, r1.Collection["speed"], r2.Collection["speed"])
	require.Equal(t, 400, r2.Ports[0].SpeedGbps, "the last swept speed is back-filled on non-slow rounds")
	require.Equal(t, 4, r2.Ports[0].Width)
	require.Equal(t, 4, r2.Ports[0].CapWidth)
	require.Equal(t, "normal", r2.Ports[0].SpeedStatus)

	runner.err = errors.New("speed sweep failed")
	r3, err := c.Collect(context.Background()) // slow round, sweep fails
	require.NoError(t, err)
	require.False(t, r3.Collection["speed"].Success)
	require.Equal(t, "speed read failed on 1/1 ports", r3.Collection["speed"].Error)
	require.Equal(t, 400, r3.Ports[0].SpeedGbps, "a failed sweep keeps the last valid speed (spec §5.3)")

	r4, err := c.Collect(context.Background()) // non-slow round: failure stays until the next sweep
	require.NoError(t, err)
	require.False(t, r4.Collection["speed"].Success)
	require.Equal(t, r3.Collection["speed"], r4.Collection["speed"])
	require.Equal(t, "speed read failed on 1/1 ports", r4.Collection["speed"].Error)

	runner.err = nil
	r5, err := c.Collect(context.Background()) // slow round, sweep succeeds again
	require.NoError(t, err)
	require.True(t, r5.Collection["speed"].Success)
	require.False(t, r4.Collection["speed"].LastSuccess.After(r5.Collection["speed"].LastSuccess))
}

func TestSpeedSourceFollowsAllFailRule(t *testing.T) {
	t.Run("all ports fail", func(t *testing.T) {
		m := &dcmi.Mock{IDs: []int{0, 1}, PortsByID: map[int][]dcmi.PortInfo{
			0: {{Mode: 0, UDie: 1, Port: 0}, {Mode: 0, UDie: 1, Port: 1}},
			1: {{Mode: 0, UDie: 1, Port: 0}},
		}}
		runner := &speedHCCN{err: errors.New("hccn_tool failed")}
		got, err := New(m, runner, fakeSysfs{}, fakeStats{}, &config.UbnetSpec{HRN5Count: 1}, 10).Collect(context.Background())
		require.NoError(t, err)
		require.False(t, got.Collection["speed"].Success)
		require.Equal(t, "speed read failed on 3/3 ports", got.Collection["speed"].Error)
		for _, p := range got.Ports {
			require.Equal(t, 0, p.SpeedGbps)
		}
	})
	t.Run("one of several fails stays success", func(t *testing.T) {
		m := &dcmi.Mock{IDs: []int{0, 1}, PortsByID: map[int][]dcmi.PortInfo{
			0: {{Mode: 0, UDie: 1, Port: 0}, {Mode: 0, UDie: 1, Port: 1}},
			1: {{Mode: 0, UDie: 1, Port: 0}},
		}}
		runner := &speedHCCN{portErr: map[[3]int]error{{0, 1, 1}: errors.New("hccn_tool flake")}}
		got, err := New(m, runner, fakeSysfs{}, fakeStats{}, &config.UbnetSpec{HRN5Count: 1}, 10).Collect(context.Background())
		require.NoError(t, err)
		require.True(t, got.Collection["speed"].Success)
		require.Empty(t, got.Collection["speed"].Error)
		require.False(t, got.Collection["speed"].LastSuccess.IsZero())
		// Only the failed port lacks its speed; the others keep theirs.
		speeds := map[PortKey]int{}
		for _, p := range got.Ports {
			speeds[p.Key] = p.SpeedGbps
		}
		require.Equal(t, map[PortKey]int{{0, 1, 0}: 400, {0, 1, 1}: 0, {1, 1, 0}: 400}, speeds)
	})
	t.Run("no ports attempted leaves no speed key", func(t *testing.T) {
		m := &dcmi.Mock{IDs: []int{0}, PortsByID: map[int][]dcmi.PortInfo{0: {{Mode: 2, UDie: 1, Port: 8}}}}
		got, err := New(m, &speedHCCN{err: errors.New("would fail")}, fakeSysfs{}, fakeStats{}, &config.UbnetSpec{}, 10).Collect(context.Background())
		require.NoError(t, err)
		require.NotContains(t, got.Collection, "speed")
	})
}

// Degraded speed must stay visible on every round between slow sweeps: ub_speed
// only looks at the snapshot, and the annotation would flap if the speed fields
// were present on the slow round only.
func TestDegradedSpeedPersistsBetweenSlowSweeps(t *testing.T) {
	m := &dcmi.Mock{IDs: []int{0}, PortsByID: map[int][]dcmi.PortInfo{0: {{Mode: 0, UDie: 1, Port: 0}}}}
	runner := &speedHCCN{portInfo: map[[3]int]hccn.SpeedInfo{
		{0, 1, 0}: {Device: 0, UDie: 1, Port: 0, SpeedGbps: 200, CapWidth: 4, Width: 4, Status: "normal"},
	}}
	c := New(m, runner, fakeSysfs{}, fakeStats{}, &config.UbnetSpec{HRN5Count: 1}, 3)
	for round := 1; round <= 3; round++ {
		got, err := c.Collect(context.Background())
		require.NoError(t, err)
		require.Equal(t, 200, got.Ports[0].SpeedGbps, "round %d", round)
		require.Equal(t, "normal", got.Ports[0].SpeedStatus)
		require.Less(t, got.Ports[0].SpeedGbps, 400, "ub_speed critical on round %d", round)
	}
}

func TestSpeedCacheDropsVanishedPortsAndNeverInventsValues(t *testing.T) {
	m := &dcmi.Mock{IDs: []int{0}, PortsByID: map[int][]dcmi.PortInfo{
		0: {{Mode: 0, UDie: 1, Port: 0}, {Mode: 0, UDie: 1, Port: 1}},
	}}
	runner := &speedHCCN{portInfo: map[[3]int]hccn.SpeedInfo{
		{0, 1, 1}: {Device: 0, UDie: 1, Port: 1, SpeedGbps: 200, CapWidth: 4, Width: 2, Status: "normal"},
	}}
	// slowEvery 3: rounds 1 and 4 are slow, 2 and 3 are not.
	c := New(m, runner, fakeSysfs{}, fakeStats{}, &config.UbnetSpec{HRN5Count: 1}, 3)

	r1, err := c.Collect(context.Background()) // slow: port 0 at 400, port 1 at 200/width 2
	require.NoError(t, err)
	require.Len(t, r1.Ports, 2)
	require.Equal(t, 400, r1.Ports[0].SpeedGbps)
	require.Equal(t, 200, r1.Ports[1].SpeedGbps)
	require.Equal(t, 2, r1.Ports[1].Width)

	// Port 1 disappears on a non-slow round; port 0 keeps its cached speed.
	m.PortsByID[0] = []dcmi.PortInfo{{Mode: 0, UDie: 1, Port: 0}}
	r2, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.Len(t, r2.Ports, 1)
	require.Equal(t, 400, r2.Ports[0].SpeedGbps)

	// Port 1 comes back on a non-slow round: the old sample must be gone, so
	// it has no speed until the next sweep.
	m.PortsByID[0] = []dcmi.PortInfo{{Mode: 0, UDie: 1, Port: 0}, {Mode: 0, UDie: 1, Port: 1}}
	r3, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.Len(t, r3.Ports, 2)
	require.Equal(t, 400, r3.Ports[0].SpeedGbps)
	require.Equal(t, 0, r3.Ports[1].SpeedGbps, "a port that reappeared must not inherit its old sample")
	require.Equal(t, "", r3.Ports[1].SpeedStatus)
	require.Equal(t, 0, r3.Ports[1].Width)

	// A port that was never swept has zero values.
	m2 := &dcmi.Mock{IDs: []int{0}, PortsByID: map[int][]dcmi.PortInfo{0: {{Mode: 0, UDie: 1, Port: 0}}}}
	c2 := New(m2, &speedHCCN{err: errors.New("sweep failed")}, fakeSysfs{}, fakeStats{}, &config.UbnetSpec{HRN5Count: 1}, 10)
	never, err := c2.Collect(context.Background())
	require.NoError(t, err)
	require.Equal(t, 0, never.Ports[0].SpeedGbps)
	require.Equal(t, "", never.Ports[0].SpeedStatus)
}

func TestResamplePreservesBackfilledSpeed(t *testing.T) {
	m := &dcmi.Mock{IDs: []int{0}, PortsByID: map[int][]dcmi.PortInfo{0: {{Mode: 0, UDie: 1, Port: 0}}}, StatsByKey: map[string]dcmi.PortPktStats{"0/1/0": {CRCErrorSum: 1}}}
	runner := &speedHCCN{portInfo: map[[3]int]hccn.SpeedInfo{{0, 1, 0}: {Device: 0, UDie: 1, Port: 0, SpeedGbps: 200, CapWidth: 4, Width: 4, Status: "normal"}}}
	c := New(m, runner, fakeSysfs{}, fakeStats{}, &config.UbnetSpec{HRN5Count: 1}, 2)
	_, err := c.Collect(context.Background()) // slow
	require.NoError(t, err)
	r2, err := c.Collect(context.Background()) // non-slow, back-filled
	require.NoError(t, err)
	require.Equal(t, 200, r2.Ports[0].SpeedGbps)
	resampled, err := c.Resample(context.Background())
	require.NoError(t, err)
	require.Equal(t, 200, resampled.Ports[0].SpeedGbps)
	require.Equal(t, 4, resampled.Ports[0].Width)
	require.Equal(t, "normal", resampled.Ports[0].SpeedStatus)
}

// judgedNICFields mirrors nicErrorFields in components/ubnet/checker (kept in
// sync by TestJudgedNICFieldsPassCollectorFilter there).
var judgedNICFields = []string{
	"rx_errors", "tx_errors", "rx_crc_errors", "rx_missed_errors", "rx_frame_errors",
	"rx_fifo_errors", "rx_length_errors", "rx_over_errors", "mac_rx_fcs_err_pkt_num",
	"mac_rx_sym_err_pkt_num", "mac_tx_err_all_pkt_num", "netdev_tx_timeout", "link_down_events_phy",
}

func TestKeepNICCounter(t *testing.T) {
	t.Run("all 13 judged fields pass", func(t *testing.T) {
		require.Len(t, judgedNICFields, 13)
		for _, name := range judgedNICFields {
			require.True(t, KeepNICCounter(name), name)
		}
	})
	t.Run("traffic counters are rejected", func(t *testing.T) {
		for _, name := range []string{"rx_bytes", "tx_packets", "rx_packets", "tx_bytes", "rx_unicast_packets", "tx_multicast_packets", "rx_jabbers", ""} {
			require.False(t, KeepNICCounter(name), name)
		}
	})
	t.Run("matching is case-insensitive", func(t *testing.T) {
		require.True(t, KeepNICCounter("RX_CRC_ERRORS"))
		require.True(t, KeepNICCounter("Link_Down_Events_Phy"))
	})
	t.Run("every substring is honoured", func(t *testing.T) {
		for _, sub := range []string{"crc", "err", "drop", "pause", "pfc", "discard", "fifo", "miss", "timeout", "reset", "flap", "down"} {
			require.True(t, KeepNICCounter("x_"+sub+"_y"), sub)
		}
	})
}

func TestEthtoolParseStatsOutputSatisfiesKeepNICCounter(t *testing.T) {
	raw := []byte("NIC statistics:\n" +
		"     rx_packets: 10\n     rx_bytes: 20\n     tx_packets: 30\n     tx_bytes: 40\n" +
		"     rx_crc_errors: 3\n     rx_errors: 1\n     tx_errors: 2\n     rx_missed_errors: 0\n" +
		"     rx_frame_errors: 0\n     rx_fifo_errors: 0\n     rx_length_errors: 0\n     rx_over_errors: 0\n" +
		"     mac_rx_fcs_err_pkt_num: 0\n     mac_rx_sym_err_pkt_num: 0\n     mac_tx_err_all_pkt_num: 0\n" +
		"     netdev_tx_timeout: 0\n     link_down_events_phy: 0\n     rx_pause: 5\n     tx_discards: 6\n" +
		"     rx_out_of_buffer: 7\n     tx_pfc_packets: 8\n     rx_flap_count: 9\n     reset_count: 2\n")
	parsed, err := ethtool.ParseStats(raw)
	require.NoError(t, err)
	require.NotEmpty(t, parsed)
	for name := range parsed {
		require.True(t, KeepNICCounter(name), name)
	}
	for _, name := range judgedNICFields {
		require.Contains(t, parsed, name)
	}
}

func TestCollectorNarrowsUnfilteredNICCounters(t *testing.T) {
	m := &dcmi.Mock{IDs: []int{0}, PortsByID: map[int][]dcmi.PortInfo{0: {{Mode: 0, UDie: 1, Port: 0}}},
		StatsCountersByKey: map[string]map[string]uint64{"0/1/0": {"crc_error_sum": 10, "core_mib_rxpkts": 999}}}
	stats := &perNetdevStats{values: map[string]map[string]uint64{"ens0f0": {"rx_bytes": 100, "tx_packets": 200, "rx_crc_errors": 4, "rx_errors": 1}}}
	sys := fakeSysfs{ports: []sysfs.Port{{Name: "hrn5_0", Netdev: "ens0f0"}}}
	c := New(m, fakeHCCN{}, sys, stats, &config.UbnetSpec{HRN5Count: 1}, 10)

	first, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.Equal(t, map[string]uint64{"rx_crc_errors": 4, "rx_errors": 1}, first.HostPorts[0].Counters)
	require.Equal(t, map[string]uint64{"rx_crc_errors": 0, "rx_errors": 0}, first.HostPorts[0].CounterDelta)
	// Port counters are never filtered.
	require.Equal(t, uint64(999), first.Ports[0].Counters["core_mib_rxpkts"])

	stats.values["ens0f0"] = map[string]uint64{"rx_bytes": 150, "tx_packets": 260, "rx_crc_errors": 9, "rx_errors": 1}
	second, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.Equal(t, map[string]uint64{"rx_crc_errors": 9, "rx_errors": 1}, second.HostPorts[0].Counters)
	require.Equal(t, map[string]uint64{"rx_crc_errors": 5, "rx_errors": 0}, second.HostPorts[0].CounterDelta)

	stats.values["ens0f0"] = map[string]uint64{"rx_bytes": 900, "tx_packets": 900, "rx_crc_errors": 12, "rx_errors": 2}
	resampled, err := c.Resample(context.Background())
	require.NoError(t, err)
	require.Equal(t, map[string]uint64{"rx_crc_errors": 12, "rx_errors": 2}, resampled.HostPorts[0].Counters)
	require.Equal(t, map[string]uint64{"rx_crc_errors": 3, "rx_errors": 1}, resampled.HostPorts[0].CounterDelta)
}

func TestResampleAdvancesTimeOnlyWhenAReadSucceeds(t *testing.T) {
	m := &failingPortDCMI{Mock: &dcmi.Mock{IDs: []int{0}, PortsByID: map[int][]dcmi.PortInfo{0: {{Mode: 0, UDie: 1, Port: 0}}}, StatsByKey: map[string]dcmi.PortPktStats{"0/1/0": {CRCErrorSum: 1}}}}
	stats := &mutableStats{values: map[string]uint64{"rx_crc_errors": 0}}
	c := New(m, &countingHCCN{}, fakeSysfs{ports: []sysfs.Port{{Name: "hrn5_0", Netdev: "ens0f0"}}}, stats, &config.UbnetSpec{HRN5Count: 1}, 10)
	first, err := c.Collect(context.Background())
	require.NoError(t, err)

	t.Run("every re-read fails keeps the snapshot time", func(t *testing.T) {
		m.fail = true
		stats.err = errors.New("ethtool failed")
		got, err := c.Resample(context.Background())
		require.NoError(t, err)
		require.Equal(t, first.Time, got.Time)
	})
	t.Run("only the host re-read succeeds advances the time", func(t *testing.T) {
		m.fail = true
		stats.err = nil
		got, err := c.Resample(context.Background())
		require.NoError(t, err)
		require.True(t, got.Time.After(first.Time))
	})
	t.Run("only the port re-read succeeds advances the time", func(t *testing.T) {
		m.fail = false
		stats.err = errors.New("ethtool failed")
		got, err := c.Resample(context.Background())
		require.NoError(t, err)
		require.True(t, got.Time.After(first.Time))
	})
}

func TestCollectionStateRecordsPartialFailures(t *testing.T) {
	sys := fakeSysfs{ports: []sysfs.Port{{Name: "hrn5_0", Netdev: "ens0f0"}, {Name: "hrn5_1", Netdev: "ens0f1"}}}
	stats := &perNetdevStats{values: map[string]map[string]uint64{"ens0f0": {"rx_crc_errors": 1}}, errs: map[string]error{"ens0f1": errors.New("ethtool failed")}}
	m := &dcmi.Mock{IDs: []int{0, 1}, PortsByID: map[int][]dcmi.PortInfo{0: {{Mode: 0, UDie: 1, Port: 0}}, 1: {{Mode: 0, UDie: 1, Port: 0}}},
		Errors: map[string]error{"port_pkt_stats:1/1/0": errors.New("stats failed")}}
	runner := &speedHCCN{portErr: map[[3]int]error{{1, 1, 0}: errors.New("speed failed")}}
	got, err := New(m, runner, sys, stats, &config.UbnetSpec{HRN5Count: 1}, 10).Collect(context.Background())
	require.NoError(t, err)
	for source, want := range map[string]int{"nic": 1, "counters": 1, "speed": 1} {
		state := got.Collection[source]
		require.True(t, state.Success, source)
		require.True(t, state.Partial, source)
		require.Equal(t, want, state.PartialErrors, source)
		require.Empty(t, state.Error, source)
	}
	// Device-group source: one of two devices' dev_info fails.
	runner2 := errorHCCN{devErr: map[int]error{1: errors.New("dev info failed")}}
	got, err = New(m, runner2, fakeSysfs{}, fakeStats{}, &config.UbnetSpec{HRN5Count: 1}, 10).Collect(context.Background())
	require.NoError(t, err)
	// counters fails on 1/2 ports stays success+partial; link is partial on 1/2 devices.
	require.True(t, got.Collection["link"].Success)
	require.True(t, got.Collection["link"].Partial)
	require.Equal(t, 1, got.Collection["link"].PartialErrors)
	require.True(t, got.Collection["counters"].Success)
	require.True(t, got.Collection["counters"].Partial)
	require.Equal(t, 1, got.Collection["counters"].PartialErrors)
}

// versionHCCN is a fake whose hccn.Version can be configured and counted.
type versionHCCN struct {
	speedHCCN
	info  hccn.VersionInfo
	err   error
	mu    sync.Mutex
	calls int
}

func (v *versionHCCN) Version(context.Context, int) (hccn.VersionInfo, error) {
	v.mu.Lock()
	v.calls++
	v.mu.Unlock()
	if v.err != nil {
		return hccn.VersionInfo{}, v.err
	}
	return v.info, nil
}
func (v *versionHCCN) versionCalls() int {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.calls
}

func TestCollectorReadsNetworkVersionOncePerRound(t *testing.T) {
	m := &dcmi.Mock{IDs: []int{0, 1}, PortsByID: map[int][]dcmi.PortInfo{0: {{Mode: 0, UDie: 1, Port: 0}}, 1: {{Mode: 0, UDie: 1, Port: 0}}}}
	runner := &versionHCCN{info: hccn.VersionInfo{Driver: "1.2.3", Firmware: "4.5.6"}}
	c := New(m, runner, fakeSysfs{}, fakeStats{}, &config.UbnetSpec{HRN5Count: 1}, 10)

	got, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.Equal(t, 1, runner.versionCalls(), "once per round, not per device or per port")
	require.Equal(t, "1.2.3", got.NetworkDriver)
	require.Equal(t, "4.5.6", got.NetworkFirmware)
	for source, state := range got.Collection {
		require.True(t, state.Success, source)
	}

	// A failed version read leaves both fields empty and does not fail any
	// collection source, and still runs once per round.
	runner.err = errors.New("hccn_tool -version failed")
	got, err = c.Collect(context.Background())
	require.NoError(t, err)
	require.Equal(t, 2, runner.versionCalls())
	require.Empty(t, got.NetworkDriver)
	require.Empty(t, got.NetworkFirmware)
	for source, state := range got.Collection {
		require.True(t, state.Success, source)
	}

	// Non-slow rounds run it too.
	got, err = c.Collect(context.Background())
	require.NoError(t, err)
	require.Equal(t, 3, runner.versionCalls())
}
