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
package checker

import (
	"context"
	"testing"

	"github.com/scitix/sichek/components/common"
	"github.com/scitix/sichek/components/ubnet/collector"
	"github.com/scitix/sichek/components/ubnet/config"
	"github.com/scitix/sichek/consts"
	"github.com/stretchr/testify/require"
)

func upPort(id, device, udie, port int) collector.PortSnapshot {
	return collector.PortSnapshot{Key: collector.PortKey{Device: device, UDie: udie, Port: port}, LinkStatus: "UP"}
}
func downPort(device, udie, port int) collector.PortSnapshot {
	return collector.PortSnapshot{Key: collector.PortKey{Device: device, UDie: udie, Port: port}, LinkStatus: "DOWN"}
}

func TestUBLinkCheckerLevelsByDownPortCount(t *testing.T) {
	c := NewUBLinkChecker()
	ctx := context.Background()
	down1 := collector.Snapshot{Ports: []collector.PortSnapshot{upPort(0, 0, 0, 0), downPort(0, 0, 1)}}
	got, err := c.Check(ctx, &down1)
	require.NoError(t, err)
	require.Equal(t, consts.StatusAbnormal, got.Status)
	require.Equal(t, consts.LevelWarning, got.Level)
	require.Equal(t, "0/0/1", got.Device)

	down2 := collector.Snapshot{Ports: []collector.PortSnapshot{upPort(0, 0, 0, 0), downPort(0, 0, 1), downPort(0, 0, 2)}}
	got, err = c.Check(ctx, &down2)
	require.NoError(t, err)
	require.Equal(t, consts.LevelCritical, got.Level)
	require.Equal(t, "0/0/1,0/0/2", got.Device)

	allDown := collector.Snapshot{Ports: []collector.PortSnapshot{downPort(0, 0, 0), downPort(0, 0, 1)}}
	got, err = c.Check(ctx, &allDown)
	require.NoError(t, err)
	require.Equal(t, consts.LevelCritical, got.Level)
	require.Contains(t, got.Detail, "all ports down (switch side?)")
}

func TestUBLinkCheckerIgnoresEmptyStatusAndFailedDevInfo(t *testing.T) {
	c := NewUBLinkChecker()
	s := &collector.Snapshot{
		Devices: []collector.DeviceSnapshot{{ID: 0, DevInfoOK: false}, {ID: 1, DevInfoOK: true}},
		Ports: []collector.PortSnapshot{
			{Key: collector.PortKey{Device: 0, UDie: 0, Port: 0}}, // dev_info failed, no status
			upPort(1, 1, 0, 0),
		},
	}
	got, err := c.Check(context.Background(), s)
	require.NoError(t, err)
	require.Equal(t, consts.StatusNormal, got.Status)

	// Only a device with DevInfoOK=false: no status reported must not be down.
	s2 := &collector.Snapshot{
		Devices: []collector.DeviceSnapshot{{ID: 0, DevInfoOK: false}},
		Ports:   []collector.PortSnapshot{{Key: collector.PortKey{Device: 0}}},
	}
	got, err = c.Check(context.Background(), s2)
	require.NoError(t, err)
	require.Equal(t, consts.StatusNormal, got.Status)
}

func TestUBLinkCheckerIgnoresStaleStatusOfFailedDevInfo(t *testing.T) {
	c := NewUBLinkChecker()
	// A failed dev_info on device 0 leaves whatever residual LinkStatus the
	// port has untrustworthy; it must not count as down.
	s := &collector.Snapshot{
		Devices: []collector.DeviceSnapshot{{ID: 0, DevInfoOK: false}},
		Ports:   []collector.PortSnapshot{{Key: collector.PortKey{Device: 0, UDie: 0, Port: 0}, LinkStatus: "DOWN"}},
	}
	got, err := c.Check(context.Background(), s)
	require.NoError(t, err)
	require.Equal(t, consts.StatusNormal, got.Status)

	// Same residual DOWN status plus a real DOWN on a healthy device: only
	// the healthy device's port is reported.
	s2 := &collector.Snapshot{
		Devices: []collector.DeviceSnapshot{{ID: 0, DevInfoOK: false}, {ID: 1, DevInfoOK: true}},
		Ports: []collector.PortSnapshot{
			{Key: collector.PortKey{Device: 0, UDie: 0, Port: 0}, LinkStatus: "DOWN"},
			{Key: collector.PortKey{Device: 1, UDie: 0, Port: 1}, LinkStatus: "DOWN"},
			upPort(1, 1, 0, 2),
		},
	}
	got, err = c.Check(context.Background(), s2)
	require.NoError(t, err)
	require.Equal(t, consts.StatusAbnormal, got.Status)
	require.Equal(t, consts.LevelWarning, got.Level)
	require.Equal(t, "1/0/1", got.Device)
}

func TestUBSpeedCheckerRejectsDegradedWidth(t *testing.T) {
	checker := NewUBSpeedChecker(&config.UbnetSpec{MinSpeedGbps: 400})
	got, err := checker.Check(context.Background(), &collector.Snapshot{Ports: []collector.PortSnapshot{{Key: collector.PortKey{Device: 0}, SpeedGbps: 200, CapWidth: 4, Width: 4, SpeedStatus: "normal"}}})
	require.NoError(t, err)
	require.Equal(t, consts.LevelCritical, got.Level)
}

func TestUBSpeedCheckerCriticalWinsOverEarlierWidthWarning(t *testing.T) {
	c := NewUBSpeedChecker(&config.UbnetSpec{MinSpeedGbps: 400})
	s := &collector.Snapshot{Ports: []collector.PortSnapshot{
		{Key: collector.PortKey{Device: 0, UDie: 0, Port: 1}, SpeedGbps: 400, CapWidth: 4, Width: 2, SpeedStatus: "normal"},
		{Key: collector.PortKey{Device: 1, UDie: 0, Port: 2}, SpeedGbps: 200, CapWidth: 4, Width: 4, SpeedStatus: "normal"},
	}}
	got, err := c.Check(context.Background(), s)
	require.NoError(t, err)
	require.Equal(t, consts.LevelCritical, got.Level)
	require.Contains(t, got.Device, "0/0/1")
	require.Contains(t, got.Device, "1/0/2")
}

func TestUBLostCheckerDetectsMissingPortsPerDevice(t *testing.T) {
	c := NewCheckers(&config.UbnetSpec{HRN5Count: 1, PortsPerDevice: 2}, nil)
	lost := c[0]
	s := &collector.Snapshot{
		HostPorts: []collector.HostPortSnapshot{{Name: "hrn5_0"}},
		Devices:   []collector.DeviceSnapshot{{ID: 3, PortListOK: true, PortCount: 1}},
		Ports:     []collector.PortSnapshot{{Key: collector.PortKey{Device: 3}}},
	}
	got, err := lost.Check(context.Background(), s)
	require.NoError(t, err)
	require.Equal(t, consts.LevelCritical, got.Level)
	require.Contains(t, got.Device, "3")
	require.Contains(t, got.Detail, "expected 2")
}

func TestUBLostCheckerReportsPortListFailureAndHealthyIsNormal(t *testing.T) {
	lost := &ubLostChecker{spec: &config.UbnetSpec{HRN5Count: 1, PortsPerDevice: 1}}
	healthy := &collector.Snapshot{
		HostPorts: []collector.HostPortSnapshot{{Name: "hrn5_0"}},
		Devices: []collector.DeviceSnapshot{
			{ID: 0, PortListOK: true, PortCount: 1},
			{ID: 1, PortListOK: true, PortCount: 1},
		},
		Ports: []collector.PortSnapshot{upPort(0, 0, 0, 0), upPort(1, 1, 0, 0)},
	}
	got, err := lost.Check(context.Background(), healthy)
	require.NoError(t, err)
	require.Equal(t, consts.StatusNormal, got.Status)

	s := &collector.Snapshot{
		HostPorts: []collector.HostPortSnapshot{{Name: "hrn5_0"}},
		Devices: []collector.DeviceSnapshot{
			{ID: 0, PortListOK: true, PortCount: 1},
			{ID: 1, PortListOK: false, Errors: []string{"port_list: port_list failed with DCMI code -1"}},
		},
		Ports: []collector.PortSnapshot{upPort(0, 0, 0, 0)},
	}
	got, err = lost.Check(context.Background(), s)
	require.NoError(t, err)
	require.Equal(t, consts.StatusAbnormal, got.Status)
	require.Equal(t, consts.LevelCritical, got.Level)
	// Per design §6.2 a DCMI port-enumeration failure is a collection failure
	// (UBCollectionFailed); ub_lost only reports positive evidence of a lost device.
	require.Equal(t, "UBCollectionFailed", got.ErrorName)
	require.Equal(t, "1", got.Device)
	require.Contains(t, got.Detail, "device 1 port enumeration failed")
	require.Contains(t, got.Detail, "port_list failed with DCMI code -1")
}

func TestUBLostReportsCollectionFailedForFailedSources(t *testing.T) {
	sysfsFailed := &collector.Snapshot{
		Collection: map[string]collector.CollectionState{"sysfs": {Error: "no hrn5 ports found"}},
	}
	got, err := (&ubLostChecker{spec: &config.UbnetSpec{HRN5Count: 8, PortsPerDevice: 17}}).Check(context.Background(), sysfsFailed)
	require.NoError(t, err)
	require.Equal(t, consts.StatusAbnormal, got.Status)
	require.Equal(t, consts.LevelCritical, got.Level)
	require.Equal(t, "UBCollectionFailed", got.ErrorName)
	require.Contains(t, got.Detail, "cannot verify device count")
	require.Contains(t, got.Detail, "no hrn5 ports found")

	portsFailed := &collector.Snapshot{
		Collection: map[string]collector.CollectionState{
			"sysfs": {Success: true},
			"ports": {Error: "DCMI enumerated 0 devices"},
		},
	}
	got, err = (&ubLostChecker{spec: &config.UbnetSpec{HRN5Count: 8, PortsPerDevice: 17}}).Check(context.Background(), portsFailed)
	require.NoError(t, err)
	require.Equal(t, consts.LevelCritical, got.Level)
	require.Equal(t, "UBCollectionFailed", got.ErrorName)
	require.Contains(t, got.Detail, "DCMI enumerated 0 devices")

	// With the sources healthy, the same empty snapshot is positive evidence of
	// a lost device (hrn5 count below spec, no UB ports).
	healthySources := &collector.Snapshot{Collection: map[string]collector.CollectionState{"sysfs": {Success: true}, "ports": {Success: true}}}
	got, err = (&ubLostChecker{spec: &config.UbnetSpec{HRN5Count: 8, PortsPerDevice: 17}}).Check(context.Background(), healthySources)
	require.NoError(t, err)
	require.Equal(t, "UBDeviceLost", got.ErrorName)
	require.Contains(t, got.Detail, "expected 8 hrn5 ports")
	require.Contains(t, got.Detail, "no UB ports found")
}

func TestUBLostOnlyReportsPositiveEvidence(t *testing.T) {
	c := &ubLostChecker{spec: &config.UbnetSpec{HRN5Count: 1, PortsPerDevice: 2}}
	// Device 1 PortList failed: that is collection, not a lost device.
	s := &collector.Snapshot{
		Collection: map[string]collector.CollectionState{"sysfs": {Success: true}, "ports": {Success: true}},
		HostPorts:  []collector.HostPortSnapshot{{Name: "hrn5_0"}},
		Devices: []collector.DeviceSnapshot{
			{ID: 0, PortListOK: true, PortCount: 2},
			{ID: 1, PortListOK: false},
		},
	}
	got, err := c.Check(context.Background(), s)
	require.NoError(t, err)
	require.Equal(t, "UBCollectionFailed", got.ErrorName)

	// Port count mismatch on a device whose enumeration succeeded stays UBDeviceLost.
	s.Devices[1] = collector.DeviceSnapshot{ID: 1, PortListOK: true, PortCount: 1}
	got, err = c.Check(context.Background(), s)
	require.NoError(t, err)
	require.Equal(t, "UBDeviceLost", got.ErrorName)
	require.Contains(t, got.Detail, "has 1 ports, expected 2")
}

func TestUBLostCheckerDetectsZeroPorts(t *testing.T) {
	c := &ubLostChecker{spec: &config.UbnetSpec{HRN5Count: 8, PortsPerDevice: 17}}
	s := &collector.Snapshot{HostPorts: make([]collector.HostPortSnapshot, 8)}
	got, err := c.Check(context.Background(), s)
	require.NoError(t, err)
	require.Equal(t, consts.LevelCritical, got.Level)
	require.Contains(t, got.Detail, "no UB ports found")
}

// Design-spec field lists, written out literally so the tests cannot certify
// themselves from the production slices.
var specErrorFields = []string{
	"crc_error_sum", "route_err_cnt_rx", "out_err_cnt_rx", "length_err_cnt_rx",
	"err_ind_cnt_rx", "out_err_cnt_tx", "length_err_cnt_tx",
	"core_mib_rxbadpkts", "core_mib_txbadpkts", "core_mib_rxbadoctets", "core_mib_txbadoctets",
}
var specPFCFields = []string{
	"core_mib_rxpfcpkts", "core_mib_txpfcpkts", "core_mib_rxpausepkts", "core_mib_txpausepkts",
}
var specNICErrorFields = []string{
	"rx_errors", "tx_errors", "rx_crc_errors", "rx_missed_errors", "rx_frame_errors",
	"rx_fifo_errors", "rx_length_errors", "rx_over_errors",
	"mac_rx_fcs_err_pkt_num", "mac_rx_sym_err_pkt_num", "mac_tx_err_all_pkt_num",
	"netdev_tx_timeout", "link_down_events_phy",
}

func TestUBErrorsCheckerReadsAllErrorFields(t *testing.T) {
	c := &ubErrorsChecker{spec: &config.UbnetSpec{}}
	require.ElementsMatch(t, specErrorFields, errorFields)
	for _, field := range specErrorFields {
		s := &collector.Snapshot{Ports: []collector.PortSnapshot{{Key: collector.PortKey{Device: 0}, CounterDelta: map[string]uint64{field: 1}}}}
		got, err := c.Check(context.Background(), s)
		require.NoError(t, err, field)
		require.Equal(t, consts.LevelWarning, got.Level, field)
		require.Equal(t, consts.StatusAbnormal, got.Status, field)
		require.Contains(t, got.Detail, field, field)
	}
	for _, field := range []string{"drop_ind_cnt_rx", "lpbk_ind_cnt_tx", "retry_req_sum", "retry_ack_sum", "err_ind_cnt_tx", "core_mib_rxpfcpkts"} {
		s := &collector.Snapshot{Ports: []collector.PortSnapshot{{Key: collector.PortKey{Device: 0}, CounterDelta: map[string]uint64{field: 1}}}}
		got, err := c.Check(context.Background(), s)
		require.NoError(t, err, field)
		require.Equal(t, consts.StatusNormal, got.Status, field)
	}
}

func TestUBErrorsCheckerCriticalDeltaAndHighestWins(t *testing.T) {
	c := &ubErrorsChecker{spec: &config.UbnetSpec{UBErrorCriticalDelta: 100}}
	s := &collector.Snapshot{Ports: []collector.PortSnapshot{
		{Key: collector.PortKey{Device: 0, UDie: 0, Port: 1}, CounterDelta: map[string]uint64{"crc_error_sum": 5}},
		{Key: collector.PortKey{Device: 1, UDie: 0, Port: 2}, CounterDelta: map[string]uint64{"route_err_cnt_rx": 1000}},
	}}
	got, err := c.Check(context.Background(), s)
	require.NoError(t, err)
	require.Equal(t, consts.LevelCritical, got.Level)
	require.Contains(t, got.Device, "0/0/1")
	require.Contains(t, got.Device, "1/0/2")
}

func TestUBPFCCheckerReadsAllPFCFields(t *testing.T) {
	c := &ubPFCChecker{spec: &config.UbnetSpec{CheckPFC: true}}
	require.ElementsMatch(t, specPFCFields, pfcFields)
	for _, field := range specPFCFields {
		s := &collector.Snapshot{Ports: []collector.PortSnapshot{{Key: collector.PortKey{Device: 0}, CounterDelta: map[string]uint64{field: 1}}}}
		got, err := c.Check(context.Background(), s)
		require.NoError(t, err, field)
		require.Equal(t, consts.LevelWarning, got.Level, field)
		require.Contains(t, got.Detail, field, field)
	}
	disabled := &ubPFCChecker{spec: &config.UbnetSpec{CheckPFC: false}}
	s := &collector.Snapshot{Ports: []collector.PortSnapshot{{Key: collector.PortKey{Device: 0}, CounterDelta: map[string]uint64{"core_mib_rxpfcpkts": 1}}}}
	got, err := disabled.Check(context.Background(), s)
	require.NoError(t, err)
	require.Equal(t, consts.StatusNormal, got.Status)
}

func TestUBNICCheckerReadsHostCounters(t *testing.T) {
	c := &ubNICChecker{}
	healthy := collector.HostPortSnapshot{Name: "hrn5_0", State: "4: ACTIVE", PhysState: "5: LinkUp", OperState: "up"}
	require.ElementsMatch(t, specNICErrorFields, nicErrorFields)
	for _, field := range specNICErrorFields {
		p := healthy
		p.CounterDelta = map[string]uint64{field: 1}
		got, err := c.Check(context.Background(), &collector.Snapshot{HostPorts: []collector.HostPortSnapshot{p}})
		require.NoError(t, err, field)
		require.Equal(t, consts.LevelWarning, got.Level, field)
	}
	got, err := c.Check(context.Background(), &collector.Snapshot{HostPorts: []collector.HostPortSnapshot{healthy}})
	require.NoError(t, err)
	require.Equal(t, consts.StatusNormal, got.Status)
}

func TestUBNICCheckerStateAndCounterPriority(t *testing.T) {
	c := &ubNICChecker{}
	s := &collector.Snapshot{HostPorts: []collector.HostPortSnapshot{
		{Name: "hrn5_0", State: "4: ACTIVE", PhysState: "5: LinkUp", OperState: "up", CounterDelta: map[string]uint64{"rx_crc_errors": 1}},
		{Name: "hrn5_1", State: "1: DOWN", PhysState: "5: LinkUp", OperState: "up"},
	}}
	got, err := c.Check(context.Background(), s)
	require.NoError(t, err)
	require.Equal(t, consts.LevelCritical, got.Level)
	require.Contains(t, got.Device, "hrn5_0")
	require.Contains(t, got.Device, "hrn5_1")
}

func TestUBCollectCheckerStaleRoundsAndEmptyHostPorts(t *testing.T) {
	c := &ubCollectChecker{}
	hosts := []collector.HostPortSnapshot{{Name: "hrn5_0"}}
	for _, rounds := range []int{1, 2, 3} {
		got, err := c.Check(context.Background(), &collector.Snapshot{Stale: true, StaleRounds: rounds, HostPorts: hosts})
		require.NoError(t, err)
		require.Equal(t, consts.StatusNormal, got.Status, rounds)
		require.Contains(t, got.Detail, "stale for")
	}
	got, err := c.Check(context.Background(), &collector.Snapshot{Stale: true, StaleRounds: 4, HostPorts: hosts})
	require.NoError(t, err)
	require.Equal(t, consts.LevelCritical, got.Level)

	got, err = c.Check(context.Background(), &collector.Snapshot{})
	require.NoError(t, err)
	require.Equal(t, consts.LevelCritical, got.Level)
	require.Contains(t, got.Detail, "hrn5")

	failed := &collector.Snapshot{HostPorts: hosts, Collection: map[string]collector.CollectionState{"ports": {Success: false, Error: "port enumeration failed on 8/8 devices"}}}
	got, err = c.Check(context.Background(), failed)
	require.NoError(t, err)
	require.Equal(t, consts.LevelCritical, got.Level)
	require.Contains(t, got.Detail, "port enumeration failed")
}

func checkerNames(checkers []common.Checker) []string {
	names := make([]string, 0, len(checkers))
	for _, c := range checkers {
		names = append(names, c.Name())
	}
	return names
}

func TestNewCheckersHonoursIgnoredList(t *testing.T) {
	spec := &config.UbnetSpec{HRN5Count: 1, PortsPerDevice: 1}
	all := []string{"ub_lost", "ub_link", "ub_speed", "ub_errors", "ub_pfc", "ub_nic", "collect"}

	t.Run("empty list keeps every checker", func(t *testing.T) {
		require.Equal(t, all, checkerNames(NewCheckers(spec, nil)))
		require.Equal(t, all, checkerNames(NewCheckers(spec, []string{})))
	})
	t.Run("named checker is dropped and the others stay", func(t *testing.T) {
		got := checkerNames(NewCheckers(spec, []string{"ub_pfc"}))
		require.NotContains(t, got, "ub_pfc")
		require.ElementsMatch(t, []string{"ub_lost", "ub_link", "ub_speed", "ub_errors", "ub_nic", "collect"}, got)
	})
	t.Run("unknown name drops nothing", func(t *testing.T) {
		require.Equal(t, all, checkerNames(NewCheckers(spec, []string{"no_such_checker"})))
	})
	t.Run("collect can be ignored without changing the rest", func(t *testing.T) {
		got := checkerNames(NewCheckers(spec, []string{"collect"}))
		require.NotContains(t, got, "collect")
		require.Equal(t, []string{"ub_lost", "ub_link", "ub_speed", "ub_errors", "ub_pfc", "ub_nic"}, got)
	})
}

// The collector narrows the NIC counters to the error-class subset before the
// snapshot reaches the checkers. Every field ub_nic judges must survive that
// filter, otherwise a real increase would be judged against a missing counter.
func TestJudgedNICFieldsPassCollectorFilter(t *testing.T) {
	require.Len(t, nicErrorFields, 13)
	for _, name := range nicErrorFields {
		require.True(t, collector.KeepNICCounter(name), name)
	}
}

func TestUBCollectCheckerSurfacesPartialFailuresAsInfo(t *testing.T) {
	c := &ubCollectChecker{}
	s := &collector.Snapshot{
		HostPorts: []collector.HostPortSnapshot{{Name: "hrn5_0"}},
		Collection: map[string]collector.CollectionState{
			"sysfs": {Success: true}, "ports": {Success: true}, "link": {Success: true},
			"counters": {Success: true, Partial: true, PartialErrors: 1},
			"nic":      {Success: true},
		},
	}
	got, err := c.Check(context.Background(), s)
	require.NoError(t, err)
	require.Equal(t, consts.StatusNormal, got.Status, "a partial failure is not Critical")
	require.Equal(t, consts.LevelInfo, got.Level)
	require.Contains(t, got.Detail, "partial read failures: counters 1")
}

func TestUBLinkCheckerReportsEmptyStatusOnHealthyDevInfo(t *testing.T) {
	c := NewUBLinkChecker()
	// Device 1's dev_info succeeded but the port has no link status: that is
	// unknown, counted as a reported problem at Warning level, never silently UP.
	s := &collector.Snapshot{
		Devices: []collector.DeviceSnapshot{{ID: 0, DevInfoOK: true}, {ID: 1, DevInfoOK: true}},
		Ports: []collector.PortSnapshot{
			upPort(0, 0, 0, 0),
			{Key: collector.PortKey{Device: 1, UDie: 0, Port: 2}},
		},
	}
	got, err := c.Check(context.Background(), s)
	require.NoError(t, err)
	require.Equal(t, consts.StatusAbnormal, got.Status)
	require.Equal(t, consts.LevelWarning, got.Level)
	require.Equal(t, "1/0/2", got.Device)
	require.Contains(t, got.Detail, "link status unknown")

	// The same holds when the device is not listed at all in Devices (cannot be
	// assumed failed dev_info).
	s2 := &collector.Snapshot{Ports: []collector.PortSnapshot{{Key: collector.PortKey{Device: 5, UDie: 0, Port: 0}}}}
	got, err = c.Check(context.Background(), s2)
	require.NoError(t, err)
	require.Equal(t, consts.StatusAbnormal, got.Status)
	require.Equal(t, consts.LevelWarning, got.Level)
	require.Equal(t, "5/0/0", got.Device)
}
