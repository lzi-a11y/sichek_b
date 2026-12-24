/*
Copyright 2024 The Scitix Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
*/
package config

import (
	"time"

	"github.com/scitix/sichek/components/common"
)

type AscendUserConfig struct {
	Ascend *AscendConfig `json:"ascend" yaml:"ascend"`
}

type AscendConfig struct {
	Enable             bool            `json:"enable" yaml:"enable"`
	QueryInterval      common.Duration `json:"query_interval" yaml:"query_interval"`
	CacheSize          int64           `json:"cache_size" yaml:"cache_size"`
	EnableMetrics      bool            `json:"enable_metrics" yaml:"enable_metrics"`
	OneShotDeltaWindow common.Duration `json:"one_shot_delta_window" yaml:"one_shot_delta_window"`
	IgnoredCheckers    []string        `json:"ignored_checkers" yaml:"ignored_checkers"`
}

func DefaultConfig() *AscendConfig {
	return &AscendConfig{
		Enable: true, QueryInterval: common.Duration{Duration: 30 * time.Second},
		CacheSize: 5, EnableMetrics: true,
		OneShotDeltaWindow: common.Duration{Duration: 10 * time.Second},
	}
}

func (c *AscendUserConfig) ApplyDefaults() {
	if c.Ascend == nil {
		c.Ascend = DefaultConfig()
		return
	}
	defaults := DefaultConfig()
	if c.Ascend.QueryInterval.Duration <= 0 {
		c.Ascend.QueryInterval = defaults.QueryInterval
	}
	if c.Ascend.CacheSize <= 0 {
		c.Ascend.CacheSize = defaults.CacheSize
	}
	if c.Ascend.OneShotDeltaWindow.Duration <= 0 {
		c.Ascend.OneShotDeltaWindow = defaults.OneShotDeltaWindow
	}
}

func (c *AscendUserConfig) GetQueryInterval() common.Duration {
	if c.Ascend == nil {
		return common.Duration{}
	}
	return c.Ascend.QueryInterval
}
func (c *AscendUserConfig) SetQueryInterval(v common.Duration) {
	if c.Ascend == nil {
		c.Ascend = DefaultConfig()
	}
	c.Ascend.QueryInterval = v
}
