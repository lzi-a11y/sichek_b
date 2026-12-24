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
	c := New(m, runner, fakeSysfs{ports: []sysfs.Port{{Name: "hrn5_0", State: "4: ACTIVE", PhysState: "5: LinkUp", Rate: "400 Gb/sec", Netdev: "ens0f0"}}}, fakeStats{}, &config.UbnetSpec{HRN5Count: 1, PortsPerDevice: 1})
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
	c := New(m, runner, fakeSysfs{}, fakeStats{}, &config.UbnetSpec{HRN5Count: 1, PortsPerDevice: 1})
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
	c := New(m, runner, fakeSysfs{}, fakeStats{}, &config.UbnetSpec{HRN5Count: 1})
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
	c2 := New(m, runnerOne, fakeSysfs{}, fakeStats{}, &config.UbnetSpec{HRN5Count: 1})
	got2, err := c2.Collect(context.Background())
	require.NoError(t, err)
	require.True(t, got2.Collection["link"].Success)
}

func TestCollectorZeroDeviceListIsCollectionError(t *testing.T) {
	m := &dcmi.Mock{}
	c := New(m, fakeHCCN{}, fakeSysfs{}, fakeStats{}, &config.UbnetSpec{HRN5Count: 8})
	got, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.False(t, got.Collection["ports"].Success)
	require.Equal(t, "DCMI enumerated 0 devices", got.Collection["ports"].Error)
}

func TestCollectorStaleRoundsCountedOnReturnedSnapshot(t *testing.T) {
	m := &dcmi.Mock{IDs: []int{0}, PortsByID: map[int][]dcmi.PortInfo{0: {{Mode: 0}}}}
	c := New(m, fakeHCCN{}, fakeSysfs{}, fakeStats{}, &config.UbnetSpec{HRN5Count: 1})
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
	c := New(m, fakeHCCN{}, fakeSysfs{ports: []sysfs.Port{{Name: "hrn5_0", Netdev: "ens0f0"}}}, stats, &config.UbnetSpec{})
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
