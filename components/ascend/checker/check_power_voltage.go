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
	"fmt"
	"strconv"
	"strings"

	"github.com/scitix/sichek/components/ascend/collector"
	"github.com/scitix/sichek/components/ascend/config"
	"github.com/scitix/sichek/components/common"
	"github.com/scitix/sichek/consts"
)

type powerVoltageChecker struct{ spec *config.AscendSpec }

func (c *powerVoltageChecker) Name() string { return "power_voltage" }
func (c *powerVoltageChecker) Check(_ context.Context, data any) (*common.CheckerResult, error) {
	s, ok := data.(*collector.Snapshot)
	if !ok {
		return nil, fmt.Errorf("expected ascend snapshot")
	}
	r := normal(c.Name(), "NPUPowerVoltageAbnormal")
	if c.spec == nil {
		r.Curr = telemetryRange(s)
		return r, nil
	}
	level := consts.LevelInfo
	var devices, details []string
	for _, d := range s.Devices {
		devLevel := consts.LevelInfo
		if d.Power != nil && c.spec.Power.MaxW != nil && float64(*d.Power) > *c.spec.Power.MaxW {
			devLevel = consts.LevelWarning
			details = append(details, fmt.Sprintf("device %d power %.1fW > %.1fW", d.ID, *d.Power, *c.spec.Power.MaxW))
		}
		if d.Voltage != nil && c.spec.Voltage.MinV != nil && float64(*d.Voltage) < *c.spec.Voltage.MinV {
			devLevel = consts.LevelWarning
			details = append(details, fmt.Sprintf("device %d voltage %.2fV < %.2fV", d.ID, *d.Voltage, *c.spec.Voltage.MinV))
		}
		if d.Voltage != nil && c.spec.Voltage.MaxV != nil && float64(*d.Voltage) > *c.spec.Voltage.MaxV {
			devLevel = consts.LevelWarning
			details = append(details, fmt.Sprintf("device %d voltage %.2fV > %.2fV", d.ID, *d.Voltage, *c.spec.Voltage.MaxV))
		}
		if devLevel == consts.LevelInfo {
			continue
		}
		devices = append(devices, strconv.Itoa(d.ID))
		if consts.LevelPriority[devLevel] > consts.LevelPriority[level] {
			level = devLevel
		}
	}
	if level != consts.LevelInfo {
		r.Status = consts.StatusAbnormal
		r.Level = level
		r.Device = strings.Join(devices, ",")
		r.Detail = strings.Join(details, "; ")
	}
	// Observe-only (and alongside a violation): Curr carries the observed
	// max power and voltage range (design §6.1).
	r.Curr = telemetryRange(s)
	return r, nil
}

func telemetryRange(s *collector.Snapshot) string {
	var parts []string
	var maxPower float64
	havePower := false
	var minV, maxV float64
	haveV := false
	for _, d := range s.Devices {
		if d.Power != nil && (!havePower || float64(*d.Power) > maxPower) {
			maxPower, havePower = float64(*d.Power), true
		}
		if d.Voltage != nil {
			v := float64(*d.Voltage)
			if !haveV {
				minV, maxV, haveV = v, v, true
			} else {
				if v < minV {
					minV = v
				}
				if v > maxV {
					maxV = v
				}
			}
		}
	}
	if havePower {
		parts = append(parts, fmt.Sprintf("max power %.1fW", maxPower))
	}
	if haveV {
		parts = append(parts, fmt.Sprintf("voltage %.2f-%.2fV", minV, maxV))
	}
	return strings.Join(parts, ", ")
}
