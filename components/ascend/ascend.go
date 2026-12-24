/*
Copyright 2024 The Scitix Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
*/
package ascend

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/scitix/sichek/components/ascend/checker"
	"github.com/scitix/sichek/components/ascend/collector"
	"github.com/scitix/sichek/components/ascend/config"
	ascmetrics "github.com/scitix/sichek/components/ascend/metrics"
	"github.com/scitix/sichek/components/common"
	"github.com/scitix/sichek/consts"
	"github.com/scitix/sichek/pkg/ascend/dcmi"
	"github.com/scitix/sichek/pkg/ascend/sysfs"
	"github.com/scitix/sichek/pkg/utils"
)

type component struct {
	ctx         context.Context
	cancel      context.CancelFunc
	cfg         *config.AscendUserConfig
	collector   *collector.Collector
	checkers    []common.Checker
	metrics     *ascmetrics.Metrics
	dcmi        dcmi.Interface
	cacheMtx    sync.RWMutex
	cacheBuffer []*common.Result
	cacheInfo   []common.Info
	currIndex   int
	service     *common.CommonService
}

var (
	componentInstance *component
	componentOnce     sync.Once
)

func NewComponent(cfgFile, specFile string, ignored []string) (common.Component, error) {
	var err error
	componentOnce.Do(func() { componentInstance, err = newComponent(cfgFile, specFile, ignored) })
	return componentInstance, err
}
func newComponent(cfgFile, specFile string, ignored []string) (*component, error) {
	cfg := &config.AscendUserConfig{}
	_ = common.LoadUserConfig(cfgFile, cfg)
	cfg.ApplyDefaults()
	if len(ignored) > 0 {
		cfg.Ascend.IgnoredCheckers = ignored
	}
	spec, err := config.LookupSpec(specFile, "Ascend950DT")
	if err != nil {
		return nil, err
	}
	d, err := dcmi.Open("")
	if err != nil {
		return nil, err
	}
	if err = d.Init(); err != nil {
		d.Close()
		return nil, err
	}
	checks := checker.NewCheckers(spec)
	ctx, cancel := context.WithCancel(context.Background())
	comp := &component{ctx: ctx, cancel: cancel, cfg: cfg, collector: collector.New(d, sysfs.NewReader(""), spec), checkers: checks, metrics: ascmetrics.New(), dcmi: d, cacheBuffer: make([]*common.Result, cfg.Ascend.CacheSize), cacheInfo: make([]common.Info, cfg.Ascend.CacheSize)}
	comp.service = common.NewCommonService(ctx, cfg, consts.ComponentNameAscend, comp.GetTimeout(), comp.HealthCheck)
	return comp, nil
}
func (c *component) Name() string { return consts.ComponentNameAscend }
func (c *component) HealthCheck(ctx context.Context) (*common.Result, error) {
	info, err := c.collector.Collect(ctx)
	if err != nil {
		return nil, err
	}
	if c.cfg.Ascend.EnableMetrics {
		c.metrics.Export(info)
	}
	result := common.Check(ctx, c.Name(), info, c.checkers)
	c.cacheMtx.Lock()
	c.cacheBuffer[c.currIndex] = result
	c.cacheInfo[c.currIndex] = info
	c.currIndex = (c.currIndex + 1) % len(c.cacheBuffer)
	c.cacheMtx.Unlock()
	return result, nil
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
func (c *component) Start() <-chan *common.Result { return c.service.Start() }
func (c *component) Stop() error                  { c.cancel(); c.dcmi.Close(); return c.service.Stop() }
func (c *component) Status() bool                 { return c.service.Status() }
func (c *component) GetTimeout() time.Duration {
	if c.cfg.Ascend.QueryInterval.Duration > 0 {
		return c.cfg.Ascend.QueryInterval.Duration
	}
	return consts.CmdTimeout
}
func (c *component) Update(cfg common.ComponentUserConfig) error {
	v, ok := cfg.(*config.AscendUserConfig)
	if !ok {
		return fmt.Errorf("update wrong config type for ascend")
	}
	c.cfg = v
	return c.service.Update(cfg)
}
func (c *component) PrintInfo(info common.Info, result *common.Result, summary bool) bool {
	if result == nil {
		return true
	}
	pass := !(result.Status == consts.StatusAbnormal && result.Level != consts.LevelInfo)
	if summary {
		utils.PrintTitle("Ascend", "-")
		if s, ok := info.(*collector.Snapshot); ok {
			fmt.Print(formatSummary(s, result))
		}
	}
	return pass
}

func formatSummary(s *collector.Snapshot, result *common.Result) string {
	var b strings.Builder
	fmt.Fprintf(&b, "NPU devices: %d/%d\n", s.DeviceCount, s.ExpectedCount)
	b.WriteString("Device  Health  Temp(C)  Power(W)  HBM(MiB)          Boot  ECC\n")
	for _, d := range s.Devices {
		temp, power, hbm, boot, ecc := "-", "-", "-", "-", "-"
		if d.Temperature != nil {
			temp = fmt.Sprintf("%d", *d.Temperature)
		}
		if d.Power != nil {
			power = fmt.Sprintf("%.1f", *d.Power)
		}
		if d.HBM != nil {
			hbm = fmt.Sprintf("%d/%d", d.HBM.UsedMiB, d.HBM.TotalMiB)
		}
		if d.BootStatus != nil {
			boot = fmt.Sprintf("%d", *d.BootStatus)
		}
		if d.ECC != nil {
			ecc = fmt.Sprintf("S:%d D:%d", d.ECC.TotalSingleBit, d.ECC.TotalDoubleBit)
		}
		fmt.Fprintf(&b, "%-7d %-7d %-8s %-9s %-16s %-5s %s\n", d.ID, d.Health, temp, power, hbm, boot, ecc)
	}
	b.WriteString("Checkers:\n")
	for _, checker := range result.Checkers {
		status := "PASS"
		if checker.Status == consts.StatusAbnormal {
			status = strings.ToUpper(checker.Level)
		}
		fmt.Fprintf(&b, "  %-28s %-8s", checker.ErrorName, status)
		if checker.Device != "" {
			fmt.Fprintf(&b, " device=%s", checker.Device)
		}
		if checker.Detail != "" {
			fmt.Fprintf(&b, " %s", checker.Detail)
		}
		b.WriteByte('\n')
	}
	return b.String()
}
