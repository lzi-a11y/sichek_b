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
package ubnet

import (
	"context"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/scitix/sichek/components/common"
	"github.com/scitix/sichek/components/ubnet/checker"
	"github.com/scitix/sichek/components/ubnet/collector"
	"github.com/scitix/sichek/components/ubnet/config"
	"github.com/scitix/sichek/consts"
	"github.com/scitix/sichek/pkg/ascend/dcmi"
	"github.com/scitix/sichek/pkg/ascend/hccn"
	"github.com/scitix/sichek/pkg/ascend/sysfs"
	"github.com/stretchr/testify/require"
)

func TestFormatSummaryShowsUBOverviewAndCheckers(t *testing.T) {
	result := &common.Result{Checkers: []*common.CheckerResult{{Name: "ub_link", ErrorName: "UBPortDown", Status: "normal", Level: "info"}}}
	ports := make([]collector.PortSnapshot, 136)
	for i := range ports {
		ports[i].LinkStatus = "UP"
		ports[i].SpeedGbps = 400
	}
	hosts := make([]collector.HostPortSnapshot, 8)
	for i := range hosts {
		hosts[i].State = "4: ACTIVE"
		hosts[i].PhysState = "5: LinkUp"
	}
	text := formatSummary(&collector.Snapshot{Ports: ports, HostPorts: hosts}, result, 400)
	require.Contains(t, text, "UB ports: 136/136 UP")
	require.Contains(t, text, "Speed: 136/136 at >=400Gbps")
	require.Contains(t, text, "hrn5: 8/8")
	require.Contains(t, text, "UBPortDown")
	require.Contains(t, text, "PASS")
}

func TestFormatSummaryShowsUBAbnormalPort(t *testing.T) {
	result := &common.Result{Checkers: []*common.CheckerResult{{Name: "ub_link", ErrorName: "UBPortDown", Status: "abnormal", Level: "critical", Device: "2/1/4", Detail: "2 UB ports are down"}}}
	text := formatSummary(&collector.Snapshot{Ports: []collector.PortSnapshot{{Key: collector.PortKey{Device: 2, UDie: 1, Port: 4}, LinkStatus: "DOWN"}}}, result, 400)
	require.Contains(t, text, "CRITICAL")
	require.Contains(t, text, "device=2/1/4")
	require.Contains(t, text, "2 UB ports are down")
}

func TestCollectionFailedResultIsCriticalCollectionChecker(t *testing.T) {
	r := collectionFailedResult(errors.New("open dcmi: libdcmi.so not found"))
	require.Equal(t, consts.StatusAbnormal, r.Status)
	require.Equal(t, consts.LevelCritical, r.Level)
	require.Len(t, r.Checkers, 1)
	require.Equal(t, "collect", r.Checkers[0].Name)
	require.Equal(t, "UBCollectionFailed", r.Checkers[0].ErrorName)
	require.Contains(t, r.Checkers[0].Detail, "libdcmi.so not found")
}

func TestHealthCheckWithInitErrReportsCriticalWithoutGoError(t *testing.T) {
	comp := &component{
		ctx: context.Background(), cancel: func() {},
		cfg:         &config.UbnetUserConfig{Ubnet: config.DefaultConfig()},
		initErr:     errors.New("init dcmi: failed"),
		cacheBuffer: make([]*common.Result, 2),
		cacheInfo:   make([]common.Info, 2),
	}
	res, err := comp.HealthCheck(context.Background())
	require.NoError(t, err)
	require.NotNil(t, res)
	require.Equal(t, consts.StatusAbnormal, res.Status)
	require.Equal(t, consts.LevelCritical, res.Level)
	require.Len(t, res.Checkers, 1)
	require.Equal(t, "UBCollectionFailed", res.Checkers[0].ErrorName)
	cached, _ := comp.LastResult()
	require.Equal(t, res, cached)
	comp.service = common.NewCommonService(context.Background(), comp.cfg, consts.ComponentNameUbnet, time.Second, comp.HealthCheck)
	require.NoError(t, comp.Stop())
}

func TestFormatSummaryUsesSpecSpeedThreshold(t *testing.T) {
	result := &common.Result{Checkers: []*common.CheckerResult{{Name: "ub_speed", ErrorName: "UBPortSpeedDegraded", Status: "normal", Level: "info"}}}
	known := []collector.PortSnapshot{{LinkStatus: "UP", SpeedGbps: 200}, {LinkStatus: "UP", SpeedGbps: 400}}
	for _, tc := range []struct {
		name     string
		ports    []collector.PortSnapshot
		minSpeed int
		want     string
		notWant  string
	}{
		{"both at or above threshold", known, 200, "Speed: 2/2 at >=200Gbps", "400Gbps"},
		{"one below threshold", known, 400, "Speed: 1/2 at >=400Gbps", ""},
		{"unknown speed is not OK when the spec has no minimum", []collector.PortSnapshot{{LinkStatus: "UP", SpeedGbps: 400}, {LinkStatus: "UP"}}, 0, "Speed: 1/1 at >=0Gbps", ""},
		{"no known speed", []collector.PortSnapshot{{LinkStatus: "UP"}}, 400, "Speed: unavailable", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text := formatSummary(&collector.Snapshot{Ports: tc.ports}, result, tc.minSpeed)
			require.Contains(t, text, tc.want)
			if tc.notWant != "" {
				require.NotContains(t, text, tc.notWant)
			}
		})
	}
}

func TestSlowEveryFromConfig(t *testing.T) {
	for _, tc := range []struct {
		name        string
		slow, query time.Duration
		want        int
	}{
		{"1m over 30s", time.Minute, 30 * time.Second, 2},
		{"5m over 30s", 5 * time.Minute, 30 * time.Second, 10},
		{"30s over 30s", 30 * time.Second, 30 * time.Second, 1},
		{"45s over 30s rounds up", 45 * time.Second, 30 * time.Second, 2},
		{"slower than query", 10 * time.Second, 30 * time.Second, 1},
		{"zero slow falls back to 1", 0, 30 * time.Second, 1},
		{"zero query falls back to 1", time.Minute, 0, 1},
		{"huge slow does not overflow", time.Duration(math.MaxInt64), time.Second, int((math.MaxInt64-1)/int64(time.Second) + 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, slowEveryRounds(tc.slow, tc.query))
		})
	}
}

type ubnetFakeDCMI struct {
	*dcmi.Mock
	mu    sync.Mutex
	stats int
}

func (d *ubnetFakeDCMI) PortPktStats(id, udie, port int) (dcmi.PortPktStats, error) {
	d.mu.Lock()
	d.stats++
	n := d.stats
	d.mu.Unlock()
	if n == 1 {
		return dcmi.PortPktStats{CRCErrorSum: 10}, nil
	}
	return dcmi.PortPktStats{CRCErrorSum: 14}, nil
}
func (d *ubnetFakeDCMI) statsCalls() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.stats
}

type ubnetFakeHCCN struct {
	mu         sync.Mutex
	devCalls   int
	speedCalls int
}

func (f *ubnetFakeHCCN) DevInfo(_ context.Context, id int) (hccn.DevInfo, error) {
	f.mu.Lock()
	f.devCalls++
	f.mu.Unlock()
	return hccn.DevInfo{Device: id, Ports: []hccn.LinkInfo{{Device: id, UDie: 1, Port: 0, LinkStatus: "UP", SpeedAbilityGbps: 400}}}, nil
}
func (f *ubnetFakeHCCN) Speed(_ context.Context, id, udie, port int) (hccn.SpeedInfo, error) {
	f.mu.Lock()
	f.speedCalls++
	f.mu.Unlock()
	return hccn.SpeedInfo{Device: id, UDie: udie, Port: port, SpeedGbps: 400, CapWidth: 4, Width: 4, Status: "normal"}, nil
}
func (f *ubnetFakeHCCN) Version(context.Context, int) (hccn.VersionInfo, error) {
	return hccn.VersionInfo{}, nil
}

type ubnetFakeSysfs struct{}

func (ubnetFakeSysfs) Ports() ([]sysfs.Port, error) {
	return []sysfs.Port{{Name: "hrn5_0", State: "4: ACTIVE", PhysState: "5: LinkUp", Netdev: "ens0f0"}}, nil
}
func (ubnetFakeSysfs) NetdevState(string) (string, error) { return "up", nil }
func (ubnetFakeSysfs) DavinciCount() int                  { return 1 }

type ubnetFakeStats struct{ calls int }

func (s *ubnetFakeStats) Stats(context.Context, string) (map[string]uint64, error) {
	s.calls++
	return map[string]uint64{"rx_crc_errors": uint64(s.calls * 3)}, nil
}

func newTestUbnetComponent(t *testing.T, d dcmi.Interface, runner hccn.Runner, stats collector.StatsReader, window time.Duration) *component {
	t.Helper()
	cfg := &config.UbnetUserConfig{Ubnet: config.DefaultConfig()}
	cfg.Ubnet.EnableMetrics = false
	cfg.Ubnet.OneShotDeltaWindow = common.Duration{Duration: window}
	spec := &config.UbnetSpec{HRN5Count: 1, PortsPerDevice: 1, MinSpeedGbps: 400}
	return &component{
		ctx: context.Background(), cancel: func() {},
		cfg:         cfg,
		collector:   collector.New(d, runner, ubnetFakeSysfs{}, stats, spec, 10),
		checkers:    checker.NewCheckers(spec, nil),
		spec:        spec,
		cacheBuffer: make([]*common.Result, 2),
		cacheInfo:   make([]common.Info, 2),
	}
}

func ubnetFindChecker(r *common.Result, name string) *common.CheckerResult {
	for _, c := range r.Checkers {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestOneShotHealthCheckSamplesTwiceAndFlagsCounterDelta(t *testing.T) {
	d := &ubnetFakeDCMI{Mock: &dcmi.Mock{IDs: []int{0}, PortsByID: map[int][]dcmi.PortInfo{0: {{Mode: 0, UDie: 1, Port: 0}}}}}
	runner := &ubnetFakeHCCN{}
	stats := &ubnetFakeStats{}
	comp := newTestUbnetComponent(t, d, runner, stats, 30*time.Millisecond)
	start := time.Now()
	res, err := comp.HealthCheck(context.Background())
	require.NoError(t, err)
	require.GreaterOrEqual(t, time.Since(start), 30*time.Millisecond)
	require.Equal(t, 2, d.statsCalls())
	require.Equal(t, 1, runner.devCalls)
	require.Equal(t, 1, runner.speedCalls)
	require.Equal(t, 2, stats.calls)
	errs := ubnetFindChecker(res, "ub_errors")
	require.NotNil(t, errs)
	require.Equal(t, consts.StatusAbnormal, errs.Status)
	require.Equal(t, consts.LevelWarning, errs.Level)
	info, err := comp.LastInfo()
	require.NoError(t, err)
	snap, ok := info.(*collector.Snapshot)
	require.True(t, ok)
	require.Equal(t, uint64(4), snap.Ports[0].CounterDelta["crc_error_sum"])
}

func TestOneShotHealthCheckDisabledWindowUsesBaseline(t *testing.T) {
	d := &ubnetFakeDCMI{Mock: &dcmi.Mock{IDs: []int{0}, PortsByID: map[int][]dcmi.PortInfo{0: {{Mode: 0, UDie: 1, Port: 0}}}}}
	comp := newTestUbnetComponent(t, d, &ubnetFakeHCCN{}, &ubnetFakeStats{}, 0)
	res, err := comp.HealthCheck(context.Background())
	require.NoError(t, err)
	require.Equal(t, 1, d.statsCalls())
	require.Equal(t, consts.StatusNormal, ubnetFindChecker(res, "ub_errors").Status)
}

func TestDaemonHealthCheckDoesNotResample(t *testing.T) {
	d := &ubnetFakeDCMI{Mock: &dcmi.Mock{IDs: []int{0}, PortsByID: map[int][]dcmi.PortInfo{0: {{Mode: 0, UDie: 1, Port: 0}}}}}
	comp := newTestUbnetComponent(t, d, &ubnetFakeHCCN{}, &ubnetFakeStats{}, 10*time.Second)
	comp.started.Store(true)
	res, err := comp.HealthCheck(context.Background())
	require.NoError(t, err)
	require.Equal(t, 1, d.statsCalls())
	require.Equal(t, consts.StatusNormal, ubnetFindChecker(res, "ub_errors").Status)
}

func TestOneShotHealthCheckCancelReturnsFirstSnapshot(t *testing.T) {
	d := &ubnetFakeDCMI{Mock: &dcmi.Mock{IDs: []int{0}, PortsByID: map[int][]dcmi.PortInfo{0: {{Mode: 0, UDie: 1, Port: 0}}}}}
	comp := newTestUbnetComponent(t, d, &ubnetFakeHCCN{}, &ubnetFakeStats{}, 10*time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	res, err := comp.HealthCheck(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, d.statsCalls())
	require.Equal(t, consts.StatusNormal, ubnetFindChecker(res, "ub_errors").Status)
}

func TestPrintInfoWithoutSnapshotPrintsCheckerReason(t *testing.T) {
	comp := &component{}
	res := collectionFailedResult(errors.New("open dcmi: libdcmi.so not found"))
	var pass bool
	out := captureUbnetStdout(t, func() { pass = comp.PrintInfo(nil, res, true) })
	require.False(t, pass)
	require.Contains(t, out, "UBCollectionFailed")
	require.Contains(t, out, "open dcmi: libdcmi.so not found")
}

func TestPrintInfoWithSnapshotPrintsFullSummary(t *testing.T) {
	spec := &config.UbnetSpec{MinSpeedGbps: 400}
	comp := &component{spec: spec}
	res := &common.Result{Checkers: []*common.CheckerResult{{Name: "ub_link", ErrorName: "UBPortDown", Status: "normal", Level: "info"}}}
	snap := &collector.Snapshot{Ports: []collector.PortSnapshot{{LinkStatus: "UP", SpeedGbps: 400}}}
	out := captureUbnetStdout(t, func() { comp.PrintInfo(snap, res, true) })
	require.Contains(t, out, "UB ports: 1/1 UP")
	require.Contains(t, out, "Speed: 1/1 at >=400Gbps")
	require.Contains(t, out, "UBPortDown")
}

func captureUbnetStdout(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	require.NoError(t, err)
	os.Stdout = w
	// Restore os.Stdout even if fn panics, so the pipe does not leak into
	// later tests in this binary.
	defer func() { os.Stdout = old }()
	done := make(chan string)
	go func() {
		data, _ := io.ReadAll(r)
		done <- string(data)
	}()
	fn()
	_ = w.Close()
	return <-done
}

func TestUBLostReportsSingleCardPortListFailureEndToEnd(t *testing.T) {
	d := &dcmi.Mock{
		IDs:        []int{0, 1},
		PortsByID:  map[int][]dcmi.PortInfo{0: {{Mode: 0, UDie: 1, Port: 0}}, 1: {{Mode: 0, UDie: 1, Port: 0}}},
		Errors:     map[string]error{"port_list:1": errors.New("port_list failed with DCMI code -1")},
		StatsByKey: map[string]dcmi.PortPktStats{"0/1/0": {CRCErrorSum: 1}},
	}
	comp := newTestUbnetComponent(t, d, &ubnetFakeHCCN{}, &ubnetFakeStats{}, 0)
	res, err := comp.HealthCheck(context.Background())
	require.NoError(t, err)
	info, err := comp.LastInfo()
	require.NoError(t, err)
	snap, ok := info.(*collector.Snapshot)
	require.True(t, ok)
	require.True(t, snap.Collection["ports"].Success)
	require.Len(t, snap.Devices, 2)
	require.True(t, snap.Devices[0].PortListOK)
	require.False(t, snap.Devices[1].PortListOK)
	require.Contains(t, snap.Devices[1].Errors, "port_list: port_list failed with DCMI code -1")

	// One card's PortList failed: ub_lost reports a collection failure (not a
	// lost device), while collect stays normal because the all-fail rule did
	// not trip (design §6.2).
	lost := ubnetFindChecker(res, "ub_lost")
	require.NotNil(t, lost)
	require.Equal(t, consts.StatusAbnormal, lost.Status)
	require.Equal(t, consts.LevelCritical, lost.Level)
	require.Equal(t, "UBCollectionFailed", lost.ErrorName)
	require.Equal(t, "1", lost.Device)
	require.Contains(t, lost.Detail, "port enumeration failed")
	collect := ubnetFindChecker(res, "collect")
	require.NotNil(t, collect)
	require.Equal(t, consts.StatusNormal, collect.Status)
}

func TestUpdateRebuildsCheckersAndIsRaceFree(t *testing.T) {
	d := &ubnetFakeDCMI{Mock: &dcmi.Mock{IDs: []int{0}, PortsByID: map[int][]dcmi.PortInfo{0: {{Mode: 0, UDie: 1, Port: 0}}}}}
	comp := newTestUbnetComponent(t, d, &ubnetFakeHCCN{}, &ubnetFakeStats{}, 0)
	comp.started.Store(true)
	comp.service = common.NewCommonService(context.Background(), comp.cfg, consts.ComponentNameUbnet, time.Second, comp.HealthCheck)
	defer comp.Stop()

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 50; i++ {
			cfg := &config.UbnetUserConfig{Ubnet: config.DefaultConfig()}
			cfg.Ubnet.EnableMetrics = false
			if i%2 == 0 {
				cfg.Ubnet.IgnoredCheckers = []string{"ub_pfc"}
			}
			_ = comp.Update(cfg)
		}
	}()
	for i := 0; i < 50; i++ {
		res, err := comp.HealthCheck(context.Background())
		require.NoError(t, err)
		require.NotNil(t, res)
		require.Equal(t, consts.ComponentNameUbnet, res.Item)
	}
	<-done
	comp.cfgMutex.RLock()
	checkers := comp.checkers
	comp.cfgMutex.RUnlock()
	require.Len(t, checkers, 7)
	require.NoError(t, comp.Update(&config.UbnetUserConfig{Ubnet: &config.UbnetConfig{Enable: true, EnableMetrics: false, IgnoredCheckers: []string{"ub_pfc"}}}))
	comp.cfgMutex.RLock()
	defer comp.cfgMutex.RUnlock()
	require.Len(t, comp.checkers, 6)
	for _, chk := range comp.checkers {
		require.NotEqual(t, "ub_pfc", chk.Name())
	}
}

func TestNewComponentIgnoresConfiguredCheckers(t *testing.T) {
	t.Setenv("SICHEK_ASCEND_DCMI_PATH", filepath.Join(t.TempDir(), "nonexistent", "libdcmi.so"))
	t.Run("ignored list from cfg is applied", func(t *testing.T) {
		cfgPath := filepath.Join(t.TempDir(), "cfg.yaml")
		require.NoError(t, os.WriteFile(cfgPath, []byte("ubnet:\n  ignored_checkers: [ub_pfc, ub_nic]\n"), 0o644))
		comp, err := newComponent(cfgPath, "", nil)
		require.NoError(t, err)
		names := make([]string, 0, len(comp.checkers))
		for _, chk := range comp.checkers {
			names = append(names, chk.Name())
		}
		require.ElementsMatch(t, []string{"ub_lost", "ub_link", "ub_speed", "ub_errors", "collect"}, names)
		require.NoError(t, comp.Stop())
	})
	t.Run("flag list overrides cfg", func(t *testing.T) {
		cfgPath := filepath.Join(t.TempDir(), "cfg.yaml")
		require.NoError(t, os.WriteFile(cfgPath, []byte("ubnet:\n  cache_size: 3\n  ignored_checkers: [ub_pfc, ub_nic]\n"), 0o644))
		comp, err := newComponent(cfgPath, "", []string{"ub_errors"})
		require.NoError(t, err)
		require.Len(t, comp.cacheBuffer, 3, "the cfg file was loaded")
		names := make([]string, 0, len(comp.checkers))
		for _, chk := range comp.checkers {
			names = append(names, chk.Name())
		}
		require.NotContains(t, names, "ub_errors", "the flag list wins")
		require.Contains(t, names, "ub_pfc", "the cfg list must not be applied alongside the flag list")
		require.Contains(t, names, "ub_nic")
		require.Len(t, names, 6)
		require.NoError(t, comp.Stop())
	})
	t.Run("empty flag list uses the cfg list", func(t *testing.T) {
		cfgPath := filepath.Join(t.TempDir(), "cfg.yaml")
		require.NoError(t, os.WriteFile(cfgPath, []byte("ubnet:\n  ignored_checkers: [ub_pfc]\n"), 0o644))
		comp, err := newComponent(cfgPath, "", nil)
		require.NoError(t, err)
		names := make([]string, 0, len(comp.checkers))
		for _, chk := range comp.checkers {
			names = append(names, chk.Name())
		}
		require.NotContains(t, names, "ub_pfc")
		require.Contains(t, names, "ub_nic")
		require.NoError(t, comp.Stop())
	})
}

func TestUpdateFillsMissingConfigSectionAndKeepsCheckers(t *testing.T) {
	d := &ubnetFakeDCMI{Mock: &dcmi.Mock{IDs: []int{0}, PortsByID: map[int][]dcmi.PortInfo{0: {{Mode: 0, UDie: 1, Port: 0}}}}}
	comp := newTestUbnetComponent(t, d, &ubnetFakeHCCN{}, &ubnetFakeStats{}, 0)
	comp.started.Store(true)
	comp.service = common.NewCommonService(context.Background(), comp.cfg, consts.ComponentNameUbnet, time.Second, comp.HealthCheck)
	defer comp.Stop()

	// A config with a nil Ubnet section must not leave a nil section behind:
	// HealthCheck dereferences cfg.Ubnet.OneShotDeltaWindow / EnableMetrics.
	require.NotPanics(t, func() {
		require.NoError(t, comp.Update(&config.UbnetUserConfig{}))
	})
	comp.cfgMutex.RLock()
	require.NotNil(t, comp.cfg.Ubnet, "ApplyDefaults fills the nil section")
	require.True(t, comp.cfg.Ubnet.EnableMetrics, "ApplyDefaults enables metrics")
	require.Len(t, comp.checkers, 7)
	comp.cfgMutex.RUnlock()
	// Metrics are enabled by ApplyDefaults, but this test has no Metrics
	// instance and must not register into the global Prometheus registry
	// (that would panic on a repeat run in the same test binary): turn the
	// export off before driving HealthCheck.
	comp.cfgMutex.Lock()
	comp.cfg.Ubnet.EnableMetrics = false
	comp.cfgMutex.Unlock()
	var res *common.Result
	var err error
	require.NotPanics(t, func() {
		res, err = comp.HealthCheck(context.Background())
	})
	require.NoError(t, err)
	require.NotNil(t, res)
	require.Equal(t, consts.ComponentNameUbnet, res.Item)
	require.NotPanics(t, func() {
		require.Equal(t, 30*time.Second, comp.GetTimeout())
	})

	// GetTimeout keeps a nil section safe even if one reaches the component.
	comp.cfgMutex.Lock()
	comp.cfg = &config.UbnetUserConfig{}
	comp.cfgMutex.Unlock()
	require.NotPanics(t, func() {
		require.Equal(t, consts.UbnetCmdTimeout, comp.GetTimeout())
	})

	// An Update with an explicit ignored_checkers list still rebuilds checkers.
	require.NoError(t, comp.Update(&config.UbnetUserConfig{Ubnet: &config.UbnetConfig{IgnoredCheckers: []string{"ub_pfc"}}}))
	comp.cfgMutex.RLock()
	defer comp.cfgMutex.RUnlock()
	require.Len(t, comp.checkers, 6)
	for _, chk := range comp.checkers {
		require.NotEqual(t, "ub_pfc", chk.Name())
	}
}

func TestNewComponentFailureReturnsUntypedNilOnEveryCall(t *testing.T) {
	// Package-level singleton: start from a clean slate and restore nothing
	// afterwards (this component's singleton is only used by NewComponent).
	componentInstance, componentOnce, componentErr = nil, sync.Once{}, nil
	t.Cleanup(func() { componentInstance, componentOnce, componentErr = nil, sync.Once{}, nil })

	badSpec := filepath.Join(t.TempDir(), "bad.yaml")
	require.NoError(t, os.WriteFile(badSpec, []byte("bad: [\n"), 0o644))
	cfgPath := filepath.Join(t.TempDir(), "cfg.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte("ubnet:\n  enable_metrics: false\n"), 0o644))

	comp1, err1 := NewComponent(cfgPath, badSpec, nil)
	require.Error(t, err1)
	require.Nil(t, comp1)

	// The second call skips componentOnce.Do; it must not return a typed-nil
	// component with a nil error (the daemon's `component == nil` check
	// misses a typed nil and Start() would dereference it).
	comp2, err2 := NewComponent(cfgPath, badSpec, nil)
	require.Error(t, err2)
	require.Nil(t, comp2)
	if comp2 != nil {
		_, isTypedNil := comp2.(interface{ Name() string })
		require.False(t, isTypedNil, "returned a non-nil interface")
	}
}
