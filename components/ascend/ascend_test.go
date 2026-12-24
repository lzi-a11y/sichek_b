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
package ascend

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/scitix/sichek/components/ascend/checker"
	"github.com/scitix/sichek/components/ascend/collector"
	"github.com/scitix/sichek/components/ascend/config"
	"github.com/scitix/sichek/components/common"
	"github.com/scitix/sichek/consts"
	"github.com/scitix/sichek/pkg/ascend/dcmi"
	"github.com/stretchr/testify/require"
)

func TestFormatSummaryShowsAscendOverviewAndCheckers(t *testing.T) {
	result := &common.Result{Checkers: []*common.CheckerResult{{Name: "device_lost", ErrorName: "NPUDeviceLost", Status: "normal", Level: "info"}, {Name: "fault_code", ErrorName: "NPUFaultCode", Status: "normal", Level: "info"}}}
	text := formatSummary(&collector.Snapshot{DeviceCount: 8, ExpectedCount: 8, Devices: []collector.DeviceSnapshot{{ID: 0, Health: 0}}}, result)
	require.Contains(t, text, "NPU devices: 8/8")
	require.Contains(t, text, "NPUFaultCode")
	require.Contains(t, text, "PASS")
}

func TestFormatSummaryShowsAscendAbnormalDetail(t *testing.T) {
	result := &common.Result{Checkers: []*common.CheckerResult{{Name: "fault_code", ErrorName: "NPUFaultCode", Status: "abnormal", Level: "critical", Device: "3", Detail: "device 3 code 0x40F84E00"}}}
	text := formatSummary(&collector.Snapshot{DeviceCount: 7, ExpectedCount: 8}, result)
	require.Contains(t, text, "CRITICAL")
	require.Contains(t, text, "device=3")
	require.True(t, strings.Contains(text, "0x40F84E00"))
}

func TestCollectionFailedResultIsCriticalCollectionChecker(t *testing.T) {
	r := collectionFailedResult(errors.New("open dcmi: libdcmi.so not found"))
	require.Equal(t, "abnormal", r.Status)
	require.Equal(t, "critical", r.Level)
	require.Len(t, r.Checkers, 1)
	require.Equal(t, "collect", r.Checkers[0].Name)
	require.Equal(t, "NPUCollectionFailed", r.Checkers[0].ErrorName)
	require.Equal(t, "abnormal", r.Checkers[0].Status)
	require.Equal(t, "critical", r.Checkers[0].Level)
	require.Contains(t, r.Checkers[0].Detail, "libdcmi.so not found")
}

func TestHealthCheckWithInitErrReportsCriticalWithoutGoError(t *testing.T) {
	comp := &component{
		ctx: context.Background(), cancel: func() {},
		cfg:         &config.AscendUserConfig{Ascend: config.DefaultConfig()},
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
	require.Equal(t, "collect", res.Checkers[0].Name)
	cached, _ := comp.LastResult()
	require.Equal(t, res, cached)
	// Stop must tolerate a nil dcmi handle.
	comp.service = common.NewCommonService(context.Background(), comp.cfg, "ascend", time.Second, comp.HealthCheck)
	require.NoError(t, comp.Stop())
}

func TestFormatSummaryListsFieldErrors(t *testing.T) {
	result := &common.Result{Checkers: []*common.CheckerResult{{Name: "collect", ErrorName: "NPUCollectionFailed", Status: "normal", Level: "info"}}}
	snap := &collector.Snapshot{DeviceCount: 1, ExpectedCount: 1, Devices: []collector.DeviceSnapshot{{ID: 3, Errors: []collector.FieldError{{Field: "health", Error: "health failed with DCMI code -1"}}}}, VersionErrors: []collector.FieldError{{Field: "firmware_version", Error: "imu unavailable"}}}
	text := formatSummary(snap, result)
	require.Contains(t, text, "Device 3: health read failed: health failed with DCMI code -1")
	require.Contains(t, text, "firmware_version read failed: imu unavailable")
}

type switchingECCDCMI struct {
	*dcmi.Mock
	mu    sync.Mutex
	calls int
}

func (d *switchingECCDCMI) ECC(id int) (dcmi.ECCInfo, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.calls++
	if d.calls == 1 {
		return dcmi.ECCInfo{Enabled: true}, nil
	}
	return dcmi.ECCInfo{Enabled: true, TotalDoubleBit: 1}, nil
}
func (d *switchingECCDCMI) eccCalls() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.calls
}

func newTestComponent(t *testing.T, d dcmi.Interface, window time.Duration) *component {
	t.Helper()
	cfg := &config.AscendUserConfig{Ascend: config.DefaultConfig()}
	cfg.Ascend.EnableMetrics = false
	cfg.Ascend.OneShotDeltaWindow = common.Duration{Duration: window}
	spec := config.DefaultSpec()
	return &component{
		ctx: context.Background(), cancel: func() {},
		cfg:         cfg,
		collector:   collector.New(d, nil, spec),
		checkers:    checker.NewCheckers(spec, nil),
		spec:        spec,
		cacheBuffer: make([]*common.Result, 2),
		cacheInfo:   make([]common.Info, 2),
	}
}

func findChecker(r *common.Result, name string) *common.CheckerResult {
	for _, c := range r.Checkers {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestOneShotHealthCheckSamplesTwiceAndFlagsECCDelta(t *testing.T) {
	d := &switchingECCDCMI{Mock: &dcmi.Mock{IDs: []int{0}, HealthByID: map[int]uint32{0: 0}}}
	comp := newTestComponent(t, d, 30*time.Millisecond)
	start := time.Now()
	res, err := comp.HealthCheck(context.Background())
	require.NoError(t, err)
	require.GreaterOrEqual(t, time.Since(start), 30*time.Millisecond)
	require.Equal(t, 2, d.eccCalls())
	ecc := findChecker(res, "hbm_ecc")
	require.NotNil(t, ecc)
	require.Equal(t, consts.StatusAbnormal, ecc.Status)
	require.Equal(t, consts.LevelCritical, ecc.Level)
}

func TestOneShotHealthCheckDisabledWindowUsesBaseline(t *testing.T) {
	d := &switchingECCDCMI{Mock: &dcmi.Mock{IDs: []int{0}, HealthByID: map[int]uint32{0: 0}}}
	comp := newTestComponent(t, d, 0)
	res, err := comp.HealthCheck(context.Background())
	require.NoError(t, err)
	require.Equal(t, 1, d.eccCalls())
	ecc := findChecker(res, "hbm_ecc")
	require.NotNil(t, ecc)
	require.Equal(t, consts.StatusNormal, ecc.Status)
}

func TestDaemonHealthCheckDoesNotResample(t *testing.T) {
	d := &switchingECCDCMI{Mock: &dcmi.Mock{IDs: []int{0}, HealthByID: map[int]uint32{0: 0}}}
	comp := newTestComponent(t, d, 10*time.Second)
	comp.started.Store(true)
	res, err := comp.HealthCheck(context.Background())
	require.NoError(t, err)
	require.Equal(t, 1, d.eccCalls())
	require.Equal(t, consts.StatusNormal, findChecker(res, "hbm_ecc").Status)
}

func TestOneShotHealthCheckCancelReturnsFirstSnapshot(t *testing.T) {
	d := &switchingECCDCMI{Mock: &dcmi.Mock{IDs: []int{0}, HealthByID: map[int]uint32{0: 0}}}
	comp := newTestComponent(t, d, 10*time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	res, err := comp.HealthCheck(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, d.eccCalls())
	require.Equal(t, consts.StatusNormal, findChecker(res, "hbm_ecc").Status)
}

func TestPrintInfoWithoutSnapshotPrintsCheckerReason(t *testing.T) {
	comp := &component{}
	res := collectionFailedResult(errors.New("open dcmi: libdcmi.so not found"))
	var pass bool
	out := captureStdout(t, func() { pass = comp.PrintInfo(nil, res, true) })
	require.False(t, pass)
	require.Contains(t, out, "NPUCollectionFailed")
	require.Contains(t, out, "open dcmi: libdcmi.so not found")
}

func TestNewComponentWiringWithMissingDCMILibrary(t *testing.T) {
	t.Setenv("SICHEK_ASCEND_DCMI_PATH", filepath.Join(t.TempDir(), "nonexistent", "libdcmi.so"))
	// Pass an explicit config file: an empty path falls back to the host's
	// /var/sichek/config/default_user_config.yaml, which would make this test
	// depend on machine state. Metrics stay off so nothing registers globally.
	cfgPath := writeAscendTestConfig(t, "ascend:\n  enable: false\n  enable_metrics: false\n")
	comp, err := newComponent(cfgPath, "", nil)
	require.NoError(t, err)
	require.NotNil(t, comp)
	require.Error(t, comp.initErr)
	res, err := comp.HealthCheck(context.Background())
	require.NoError(t, err)
	require.NotNil(t, res)
	require.Equal(t, consts.StatusAbnormal, res.Status)
	require.Equal(t, consts.LevelCritical, res.Level)
	require.Len(t, res.Checkers, 1)
	require.Equal(t, "collect", res.Checkers[0].Name)
	require.Equal(t, "NPUCollectionFailed", res.Checkers[0].ErrorName)
	require.Contains(t, res.Checkers[0].Detail, "nonexistent")
	require.Contains(t, res.Checkers[0].Detail, "libdcmi")
	info, err := comp.LastInfo()
	require.NoError(t, err)
	require.Nil(t, info, "no typed-nil snapshot in the cache")
	out := captureStdout(t, func() { comp.PrintInfo(info, res, true) })
	require.Contains(t, out, "NPUCollectionFailed")
	require.Contains(t, out, "nonexistent")
	require.NoError(t, comp.Stop())
}

func captureStdout(t *testing.T, fn func()) string {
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

// writeAscendTestConfig writes body to a temp config file and returns its path.
func writeAscendTestConfig(t *testing.T, body string) string {
	t.Helper()
	cfgPath := filepath.Join(t.TempDir(), "cfg.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte(body), 0o644))
	return cfgPath
}

func TestNewComponentIgnoresConfiguredCheckers(t *testing.T) {
	t.Setenv("SICHEK_ASCEND_DCMI_PATH", filepath.Join(t.TempDir(), "nonexistent", "libdcmi.so"))
	t.Run("ignored list from cfg is applied", func(t *testing.T) {
		cfgPath := filepath.Join(t.TempDir(), "cfg.yaml")
		require.NoError(t, os.WriteFile(cfgPath, []byte("ascend:\n  ignored_checkers: [hbm_ecc, boot]\n"), 0o644))
		comp, err := newComponent(cfgPath, "", nil)
		require.NoError(t, err)
		names := make([]string, 0, len(comp.checkers))
		for _, chk := range comp.checkers {
			names = append(names, chk.Name())
		}
		require.NotContains(t, names, "hbm_ecc")
		require.NotContains(t, names, "boot")
		require.Contains(t, names, "collect")
		require.NoError(t, comp.Stop())
	})
	t.Run("flag list overrides cfg", func(t *testing.T) {
		cfgPath := filepath.Join(t.TempDir(), "cfg.yaml")
		require.NoError(t, os.WriteFile(cfgPath, []byte("ascend:\n  cache_size: 3\n  ignored_checkers: [hbm_ecc, boot]\n"), 0o644))
		comp, err := newComponent(cfgPath, "", []string{"fault_code"})
		require.NoError(t, err)
		require.Len(t, comp.cacheBuffer, 3, "the cfg file was loaded")
		names := make([]string, 0, len(comp.checkers))
		for _, chk := range comp.checkers {
			names = append(names, chk.Name())
		}
		require.NotContains(t, names, "fault_code", "the flag list wins")
		require.Contains(t, names, "hbm_ecc", "the cfg list must not be applied alongside the flag list")
		require.Contains(t, names, "boot")
		require.Len(t, names, 7)
		require.NoError(t, comp.Stop())
	})
	t.Run("empty flag list uses the cfg list", func(t *testing.T) {
		cfgPath := filepath.Join(t.TempDir(), "cfg.yaml")
		require.NoError(t, os.WriteFile(cfgPath, []byte("ascend:\n  ignored_checkers: [hbm_ecc]\n"), 0o644))
		comp, err := newComponent(cfgPath, "", nil)
		require.NoError(t, err)
		names := make([]string, 0, len(comp.checkers))
		for _, chk := range comp.checkers {
			names = append(names, chk.Name())
		}
		require.NotContains(t, names, "hbm_ecc")
		require.Contains(t, names, "boot")
		require.NoError(t, comp.Stop())
	})
}

func TestUpdateRebuildsCheckersAndIsRaceFree(t *testing.T) {
	d := &switchingECCDCMI{Mock: &dcmi.Mock{IDs: []int{0}, HealthByID: map[int]uint32{0: 0}}}
	comp := newTestComponent(t, d, 0)
	comp.started.Store(true)
	comp.service = common.NewCommonService(context.Background(), comp.cfg, consts.ComponentNameAscend, time.Second, comp.HealthCheck)
	defer comp.Stop()

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 50; i++ {
			cfg := &config.AscendUserConfig{Ascend: config.DefaultConfig()}
			cfg.Ascend.EnableMetrics = false
			if i%2 == 0 {
				cfg.Ascend.IgnoredCheckers = []string{"hbm_ecc"}
			}
			_ = comp.Update(cfg)
		}
	}()
	for i := 0; i < 50; i++ {
		res, err := comp.HealthCheck(context.Background())
		require.NoError(t, err)
		require.NotNil(t, res)
		require.Equal(t, consts.ComponentNameAscend, res.Item)
	}
	<-done
	// Final Update carried an empty ignored list, so every checker is back.
	comp.cfgMutex.RLock()
	checkers := comp.checkers
	comp.cfgMutex.RUnlock()
	require.Len(t, checkers, 8)
	require.NoError(t, comp.Update(&config.AscendUserConfig{Ascend: &config.AscendConfig{Enable: true, EnableMetrics: false, IgnoredCheckers: []string{"hbm_ecc"}}}))
	comp.cfgMutex.RLock()
	defer comp.cfgMutex.RUnlock()
	require.Len(t, comp.checkers, 7)
	for _, chk := range comp.checkers {
		require.NotEqual(t, "hbm_ecc", chk.Name())
	}
}

func TestUpdateFillsMissingConfigSectionAndKeepsCheckers(t *testing.T) {
	d := &switchingECCDCMI{Mock: &dcmi.Mock{IDs: []int{0}, HealthByID: map[int]uint32{0: 0}}}
	comp := newTestComponent(t, d, 0)
	comp.started.Store(true)
	comp.service = common.NewCommonService(context.Background(), comp.cfg, consts.ComponentNameAscend, time.Second, comp.HealthCheck)
	defer comp.Stop()

	// A config with a nil Ascend section must not leave a nil section behind:
	// HealthCheck dereferences cfg.Ascend.OneShotDeltaWindow / EnableMetrics.
	require.NotPanics(t, func() {
		require.NoError(t, comp.Update(&config.AscendUserConfig{}))
	})
	comp.cfgMutex.RLock()
	require.NotNil(t, comp.cfg.Ascend, "ApplyDefaults fills the nil section")
	require.True(t, comp.cfg.Ascend.EnableMetrics, "ApplyDefaults enables metrics")
	require.Len(t, comp.checkers, 8)
	comp.cfgMutex.RUnlock()
	// Metrics are enabled by ApplyDefaults, but this test has no Metrics
	// instance and must not register into the global Prometheus registry
	// (that would panic on a repeat run in the same test binary): turn the
	// export off before driving HealthCheck.
	comp.cfgMutex.Lock()
	comp.cfg.Ascend.EnableMetrics = false
	comp.cfgMutex.Unlock()
	var res *common.Result
	var err error
	require.NotPanics(t, func() {
		res, err = comp.HealthCheck(context.Background())
	})
	require.NoError(t, err)
	require.NotNil(t, res)
	require.Equal(t, consts.ComponentNameAscend, res.Item)
	require.NotPanics(t, func() {
		require.Equal(t, 30*time.Second, comp.GetTimeout())
	})

	// GetTimeout keeps a nil section safe even if one reaches the component.
	comp.cfgMutex.Lock()
	comp.cfg = &config.AscendUserConfig{}
	comp.cfgMutex.Unlock()
	require.NotPanics(t, func() {
		require.Equal(t, consts.CmdTimeout, comp.GetTimeout())
	})

	// An Update with an explicit ignored_checkers list still rebuilds checkers.
	require.NoError(t, comp.Update(&config.AscendUserConfig{Ascend: &config.AscendConfig{IgnoredCheckers: []string{"hbm_ecc"}}}))
	comp.cfgMutex.RLock()
	defer comp.cfgMutex.RUnlock()
	require.Len(t, comp.checkers, 7)
	for _, chk := range comp.checkers {
		require.NotEqual(t, "hbm_ecc", chk.Name())
	}
}

func TestNewComponentFailureReturnsUntypedNilOnEveryCall(t *testing.T) {
	// Package-level singleton: start from a clean slate and restore nothing
	// afterwards (this component's singleton is only used by NewComponent).
	componentInstance, componentOnce, componentErr = nil, sync.Once{}, nil
	t.Cleanup(func() { componentInstance, componentOnce, componentErr = nil, sync.Once{}, nil })

	badSpec := filepath.Join(t.TempDir(), "bad.yaml")
	require.NoError(t, os.WriteFile(badSpec, []byte("bad: [\n"), 0o644))
	cfgPath := writeAscendTestConfig(t, "ascend:\n  enable_metrics: false\n")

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
