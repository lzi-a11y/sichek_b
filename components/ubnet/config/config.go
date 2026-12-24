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
package config

import (
	"time"

	"github.com/scitix/sichek/components/common"
)

type UbnetUserConfig struct {
	Ubnet *UbnetConfig `json:"ubnet" yaml:"ubnet"`
}

type UbnetConfig struct {
	Enable             bool            `json:"enable" yaml:"enable"`
	QueryInterval      common.Duration `json:"query_interval" yaml:"query_interval"`
	SlowQueryInterval  common.Duration `json:"slow_query_interval" yaml:"slow_query_interval"`
	CacheSize          int64           `json:"cache_size" yaml:"cache_size"`
	EnableMetrics      bool            `json:"enable_metrics" yaml:"enable_metrics"`
	OneShotDeltaWindow common.Duration `json:"one_shot_delta_window" yaml:"one_shot_delta_window"`
	HCCNTimeout        common.Duration `json:"hccn_timeout" yaml:"hccn_timeout"`
	HCCNMaxParallel    int             `json:"hccn_max_parallel" yaml:"hccn_max_parallel"`
	IgnoredCheckers    []string        `json:"ignored_checkers" yaml:"ignored_checkers"`
}

func DefaultConfig() *UbnetConfig {
	return &UbnetConfig{Enable: true, QueryInterval: common.Duration{Duration: 30 * time.Second}, SlowQueryInterval: common.Duration{Duration: 5 * time.Minute}, CacheSize: 5, EnableMetrics: true, OneShotDeltaWindow: common.Duration{Duration: 10 * time.Second}, HCCNTimeout: common.Duration{Duration: 5 * time.Second}, HCCNMaxParallel: 32}
}
func (c *UbnetUserConfig) ApplyDefaults() {
	if c.Ubnet == nil {
		c.Ubnet = DefaultConfig()
		return
	}
	d := DefaultConfig()
	if c.Ubnet.QueryInterval.Duration <= 0 {
		c.Ubnet.QueryInterval = d.QueryInterval
	}
	if c.Ubnet.SlowQueryInterval.Duration <= 0 {
		c.Ubnet.SlowQueryInterval = d.SlowQueryInterval
	}
	if c.Ubnet.CacheSize <= 0 {
		c.Ubnet.CacheSize = d.CacheSize
	}
	if c.Ubnet.OneShotDeltaWindow.Duration <= 0 {
		c.Ubnet.OneShotDeltaWindow = d.OneShotDeltaWindow
	}
	if c.Ubnet.HCCNTimeout.Duration <= 0 {
		c.Ubnet.HCCNTimeout = d.HCCNTimeout
	}
	if c.Ubnet.HCCNMaxParallel <= 0 {
		c.Ubnet.HCCNMaxParallel = d.HCCNMaxParallel
	}
}
func (c *UbnetUserConfig) GetQueryInterval() common.Duration {
	if c.Ubnet == nil {
		return common.Duration{}
	}
	return c.Ubnet.QueryInterval
}
func (c *UbnetUserConfig) SetQueryInterval(v common.Duration) {
	if c.Ubnet == nil {
		c.Ubnet = DefaultConfig()
	}
	c.Ubnet.QueryInterval = v
}
