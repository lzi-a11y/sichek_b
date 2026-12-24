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
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/scitix/sichek/components/common"
	"github.com/scitix/sichek/components/ubnet/checker"
	"github.com/scitix/sichek/components/ubnet/collector"
	"github.com/scitix/sichek/components/ubnet/config"
	ubmetrics "github.com/scitix/sichek/components/ubnet/metrics"
	"github.com/scitix/sichek/consts"
	"github.com/scitix/sichek/pkg/ascend/dcmi"
	"github.com/scitix/sichek/pkg/ascend/hccn"
	"github.com/scitix/sichek/pkg/ascend/sysfs"
	"github.com/scitix/sichek/pkg/utils"
)

type component struct {
	ctx    context.Context
	cancel context.CancelFunc
	cfg    *config.UbnetUserConfig
	// cfgMutex guards cfg and checkers against a concurrent Update (the
	// CommonService loop calls HealthCheck on a ticker).
	cfgMutex    sync.RWMutex
	collector   *collector.Collector
	checkers    []common.Checker
	metrics     *ubmetrics.Metrics
	dcmi        dcmi.Interface
	initErr     error
	cacheMtx    sync.RWMutex
	cacheBuffer []*common.Result
	cacheInfo   []common.Info
	currIndex   int
	service     *common.CommonService
	spec        *config.UbnetSpec
	// started is set once Start() has been called. HealthCheck called before
	// that is a one-shot CLI run and samples counters twice to observe deltas.
	started atomic.Bool
}

var (
	componentInstance *component
	componentOnce     sync.Once
	componentErr      error
)

func NewComponent(cfgFile, specFile string, ignored []string) (common.Component, error) {
	componentOnce.Do(func() { componentInstance, componentErr = newComponent(cfgFile, specFile, ignored) })
	// The singleton is built at most once. If that construction failed, the
	// following calls skip the Once: return an untyped nil interface with the
	// stored error, never the typed-nil *component (callers check
	// `component == nil`, which misses a typed nil, and Start() would panic).
	if componentInstance == nil {
		if componentErr == nil {
			return nil, fmt.Errorf("ubnet component initialization failed: component is nil but no error was returned")
		}
		return nil, componentErr
	}
	return componentInstance, componentErr
}
func newComponent(cfgFile, specFile string, ignored []string) (*component, error) {
	cfg := &config.UbnetUserConfig{}
	_ = common.LoadUserConfig(cfgFile, cfg)
	cfg.ApplyDefaults()
	if len(ignored) > 0 {
		cfg.Ubnet.IgnoredCheckers = ignored
	}
	spec, err := config.LookupSpec(specFile, "Ascend950DT")
	if err != nil {
		return nil, err
	}
	runner := hccn.NewRunner("", cfg.Ubnet.HCCNTimeout.Duration, cfg.Ubnet.HCCNMaxParallel)
	checks := checker.NewCheckers(spec, cfg.Ubnet.IgnoredCheckers)
	ctx, cancel := context.WithCancel(context.Background())
	comp := &component{ctx: ctx, cancel: cancel, cfg: cfg, checkers: checks, metrics: ubmetrics.New(), cacheBuffer: make([]*common.Result, cfg.Ubnet.CacheSize), cacheInfo: make([]common.Info, cfg.Ubnet.CacheSize), spec: spec}
	// A missing or broken DCMI library must not prevent constructing the
	// component: HealthCheck reports it as a Critical collection result so CLI
	// prints FAIL and the daemon publishes a result instead of going silent.
	d, err := dcmi.Open("")
	if err != nil {
		comp.initErr = fmt.Errorf("open dcmi: %w", err)
	} else if err = d.Init(); err != nil {
		d.Close()
		comp.initErr = fmt.Errorf("init dcmi: %w", err)
	} else {
		comp.dcmi = d
		slowEvery := slowEveryRounds(cfg.Ubnet.SlowQueryInterval.Duration, cfg.Ubnet.QueryInterval.Duration)
		comp.collector = collector.New(d, runner, sysfs.NewReader(""), nil, spec, slowEvery)
	}
	comp.service = common.NewCommonService(ctx, cfg, consts.ComponentNameUbnet, comp.GetTimeout(), comp.HealthCheck)
	return comp, nil
}

// slowEveryRounds derives the slow-path cadence in collection rounds from the
// configured intervals: ceil(slow / query), never below 1. Invalid or
// non-positive intervals fall back to 1 so the slow path is never disabled.
func slowEveryRounds(slow, query time.Duration) int {
	if slow <= 0 || query <= 0 {
		return 1
	}
	// (slow-1)/query + 1 equals ceil(slow/query) without risking overflow for a
	// slow interval near math.MaxInt64.
	return int((slow-1)/query + 1)
}

func collectionFailedResult(err error) *common.Result {
	checkerResult := &common.CheckerResult{
		Name:      "collect",
		ErrorName: "UBCollectionFailed",
		Status:    consts.StatusAbnormal,
		Level:     consts.LevelCritical,
		Detail:    err.Error(),
	}
	return &common.Result{
		Item:     consts.ComponentNameUbnet,
		Status:   consts.StatusAbnormal,
		Level:    consts.LevelCritical,
		Checkers: []*common.CheckerResult{checkerResult},
		Time:     time.Now(),
	}
}
func (c *component) Name() string { return consts.ComponentNameUbnet }
func (c *component) HealthCheck(ctx context.Context) (*common.Result, error) {
	if c.initErr != nil {
		result := collectionFailedResult(c.initErr)
		c.storeResult(result, nil)
		return result, nil
	}
	c.cfgMutex.RLock()
	cfg, checkers := c.cfg, c.checkers
	c.cfgMutex.RUnlock()
	info, err := c.collector.Collect(ctx)
	if err != nil {
		result := collectionFailedResult(err)
		c.storeResult(result, info)
		return result, nil
	}
	if !c.started.Load() && cfg.Ubnet.OneShotDeltaWindow.Duration > 0 {
		if waitDuration(ctx, cfg.Ubnet.OneShotDeltaWindow.Duration) {
			if resampled, resErr := c.collector.Resample(ctx); resErr == nil {
				info = resampled
			}
		}
	}
	if cfg.Ubnet.EnableMetrics {
		c.metrics.Export(info)
	}
	result := common.Check(ctx, c.Name(), info, checkers)
	c.storeResult(result, info)
	return result, nil
}

func (c *component) storeResult(result *common.Result, info common.Info) {
	c.cacheMtx.Lock()
	c.cacheBuffer[c.currIndex] = result
	var cachedInfo common.Info
	if snapshot, ok := info.(*collector.Snapshot); ok && snapshot != nil {
		cachedInfo = snapshot
	}
	c.cacheInfo[c.currIndex] = cachedInfo
	c.currIndex = (c.currIndex + 1) % len(c.cacheBuffer)
	c.cacheMtx.Unlock()
}
func (c *component) CacheResults() ([]*common.Result, error) {
	c.cacheMtx.RLock()
	defer c.cacheMtx.RUnlock()
	return c.cacheBuffer, nil
}
func (c *component) LastResult() (*common.Result, error) {
	c.cacheMtx.RLock()
	defer c.cacheMtx.RUnlock()
	i := c.currIndex - 1
	if i < 0 {
		i = len(c.cacheBuffer) - 1
	}
	return c.cacheBuffer[i], nil
}
func (c *component) CacheInfos() ([]common.Info, error) {
	c.cacheMtx.RLock()
	defer c.cacheMtx.RUnlock()
	return c.cacheInfo, nil
}
func (c *component) LastInfo() (common.Info, error) {
	c.cacheMtx.RLock()
	defer c.cacheMtx.RUnlock()
	i := c.currIndex - 1
	if i < 0 {
		i = len(c.cacheInfo) - 1
	}
	return c.cacheInfo[i], nil
}
func (c *component) Start() <-chan *common.Result {
	c.started.Store(true)
	return c.service.Start()
}

// waitDuration waits for d or until ctx is done. It returns true when the full
// duration elapsed and false when the context was cancelled first.
func waitDuration(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
func (c *component) Stop() error {
	c.cancel()
	if c.dcmi != nil {
		c.dcmi.Close()
	}
	return c.service.Stop()
}
func (c *component) Status() bool { return c.service.Status() }
func (c *component) GetTimeout() time.Duration {
	c.cfgMutex.RLock()
	cfg := c.cfg
	c.cfgMutex.RUnlock()
	if cfg != nil && cfg.Ubnet != nil && cfg.Ubnet.QueryInterval.Duration > 0 {
		return cfg.Ubnet.QueryInterval.Duration
	}
	return consts.UbnetCmdTimeout
}

// Update swaps the config and rebuilds the checker list. The slow-sweep
// cadence (slowEvery), the hccn.Runner timeout/parallelism and the
// CommonService checkTimeout are fixed at construction and only take effect
// on restart.
func (c *component) Update(cfg common.ComponentUserConfig) error {
	v, ok := cfg.(*config.UbnetUserConfig)
	if !ok {
		return fmt.Errorf("update wrong config type for ubnet")
	}
	// Fill a nil section and normalise zero intervals before swapping: a
	// caller passing &UbnetUserConfig{} must not leave cfg.Ubnet nil, which
	// HealthCheck and GetTimeout dereference.
	v.ApplyDefaults()
	var ignored []string
	if v.Ubnet != nil {
		ignored = v.Ubnet.IgnoredCheckers
	}
	c.cfgMutex.Lock()
	c.cfg = v
	c.checkers = checker.NewCheckers(c.spec, ignored)
	c.cfgMutex.Unlock()
	return c.service.Update(cfg)
}
func (c *component) PrintInfo(info common.Info, result *common.Result, summary bool) bool {
	if result == nil {
		return true
	}
	pass := !(result.Status == consts.StatusAbnormal && result.Level != consts.LevelInfo)
	if summary {
		utils.PrintTitle("UBNet", "-")
		if s, ok := info.(*collector.Snapshot); ok && s != nil {
			threshold := 0
			if c.spec != nil {
				threshold = c.spec.MinSpeedGbps
			}
			fmt.Print(formatSummary(s, result, threshold))
		} else {
			// No snapshot (DCMI init failure or collector error): still print
			// the checker results so the user sees why the run failed.
			var b strings.Builder
			writeCheckerResults(&b, result)
			fmt.Print(b.String())
		}
	}
	return pass
}

func formatSummary(s *collector.Snapshot, result *common.Result, minSpeedGbps int) string {
	var b strings.Builder
	up, speedOK, hrnUp := 0, 0, 0
	for _, p := range s.Ports {
		if strings.EqualFold(p.LinkStatus, "UP") {
			up++
		}
		// An unknown speed (0, e.g. no sweep yet) is never "OK", not even
		// when the spec has no minimum: it would inflate the numerator over
		// the known-speed count.
		if p.SpeedGbps > 0 && p.SpeedGbps >= minSpeedGbps {
			speedOK++
		}
	}
	for _, p := range s.HostPorts {
		if p.State == "4: ACTIVE" && p.PhysState == "5: LinkUp" {
			hrnUp++
		}
	}
	fmt.Fprintf(&b, "UB ports: %d/%d UP\n", up, len(s.Ports))
	speedKnown := 0
	for _, p := range s.Ports {
		if p.SpeedGbps > 0 {
			speedKnown++
		}
	}
	if speedKnown == 0 {
		b.WriteString("Speed: unavailable\n")
	} else {
		fmt.Fprintf(&b, "Speed: %d/%d at >=%dGbps\n", speedOK, speedKnown, minSpeedGbps)
	}
	fmt.Fprintf(&b, "hrn5: %d/%d ACTIVE, LinkUp\n", hrnUp, len(s.HostPorts))
	b.WriteString("Checkers:\n")
	writeCheckerResults(&b, result)
	return b.String()
}

func writeCheckerResults(b *strings.Builder, result *common.Result) {
	for _, checker := range result.Checkers {
		status := "PASS"
		if checker.Status == consts.StatusAbnormal {
			status = strings.ToUpper(checker.Level)
		}
		fmt.Fprintf(b, "  %-28s %-8s", checker.ErrorName, status)
		if checker.Device != "" {
			fmt.Fprintf(b, " device=%s", checker.Device)
		}
		if checker.Detail != "" {
			fmt.Fprintf(b, " %s", checker.Detail)
		}
		b.WriteByte('\n')
	}
}
