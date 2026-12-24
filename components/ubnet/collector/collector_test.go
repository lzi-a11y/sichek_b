package collector

import (
	"context"
	"errors"
	"testing"

	"github.com/scitix/sichek/components/ubnet/config"
	"github.com/scitix/sichek/pkg/ascend/dcmi"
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

type countingHCCN struct {
	devCalls   int
	speedCalls int
}

func (f *countingHCCN) DevInfo(_ context.Context, id int) (hccn.DevInfo, error) {
	f.devCalls++
	return hccn.DevInfo{Device: id, Ports: []hccn.LinkInfo{{Device: id, UDie: 1, Port: 0, LinkStatus: "UP", SpeedAbilityGbps: 400}}}, nil
}
func (f *countingHCCN) Speed(_ context.Context, id, udie, port int) (hccn.SpeedInfo, error) {
	f.speedCalls++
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
				before := runner.speedCalls
				_, err := c.Collect(context.Background())
				require.NoError(t, err)
				if runner.speedCalls > before {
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
	devCalls, speedCalls := runner.devCalls, runner.speedCalls
	firstRound := c.round

	m.StatsByKey["0/1/0"] = dcmi.PortPktStats{CRCErrorSum: 17}
	stats.values = map[string]uint64{"rx_crc_errors": 9}
	second, err := c.Resample(context.Background())
	require.NoError(t, err)
	require.Equal(t, devCalls, runner.devCalls)
	require.Equal(t, speedCalls, runner.speedCalls)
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
