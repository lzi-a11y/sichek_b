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

type temperatureChecker struct{ spec *config.AscendSpec }

func (c *temperatureChecker) Name() string { return "temperature" }
func (c *temperatureChecker) Check(_ context.Context, data any) (*common.CheckerResult, error) {
	s, ok := data.(*collector.Snapshot)
	if !ok {
		return nil, fmt.Errorf("expected ascend snapshot")
	}
	r := normal(c.Name(), "NPUTemperatureHigh")
	if c.spec == nil || (c.spec.Temperature.WarningC == nil && c.spec.Temperature.CriticalC == nil) {
		return r, nil
	}
	level := consts.LevelInfo
	var devices, details []string
	for _, d := range s.Devices {
		if d.Temperature == nil {
			continue
		}
		v := float64(*d.Temperature)
		devLevel := consts.LevelInfo
		if c.spec.Temperature.CriticalC != nil && v >= *c.spec.Temperature.CriticalC {
			devLevel = consts.LevelCritical
		} else if c.spec.Temperature.WarningC != nil && v >= *c.spec.Temperature.WarningC {
			devLevel = consts.LevelWarning
		}
		if devLevel == consts.LevelInfo {
			continue
		}
		devices = append(devices, strconv.Itoa(d.ID))
		details = append(details, fmt.Sprintf("device %d %d°C (%s)", d.ID, *d.Temperature, devLevel))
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
	return r, nil
}
