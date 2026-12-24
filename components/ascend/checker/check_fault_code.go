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
	"github.com/scitix/sichek/components/common"
	"github.com/scitix/sichek/consts"
	"github.com/scitix/sichek/pkg/ascend/faultcode"
)

type faultCodeChecker struct{ overrides map[string]string }

func NewFaultCodeChecker(overrides map[string]string) common.Checker {
	return &faultCodeChecker{overrides: overrides}
}
func (c *faultCodeChecker) Name() string { return "fault_code" }
func (c *faultCodeChecker) Check(_ context.Context, data any) (*common.CheckerResult, error) {
	s, ok := data.(*collector.Snapshot)
	if !ok {
		return nil, fmt.Errorf("expected ascend snapshot")
	}
	r := normal(c.Name(), "NPUFaultCode")
	highest := consts.LevelInfo
	var devices []string
	var details []string
	for _, d := range s.Devices {
		level := consts.LevelInfo
		if d.HealthOK {
			switch {
			case d.Health == 1:
				level = consts.LevelWarning
			case d.Health >= 2:
				level = consts.LevelCritical
			}
		}
		for _, fc := range d.FaultCodes {
			info, _ := faultcode.Lookup(fc.Code, c.overrides)
			if consts.LevelPriority[info.Level] > consts.LevelPriority[level] {
				level = info.Level
			}
			details = append(details, fmt.Sprintf("device %d code 0x%X %s", d.ID, fc.Code, fc.Description))
		}
		// Design §6.1: a non-zero health value with an empty fault-code list is
		// still reported, with a Detail saying the list was empty.
		if level != consts.LevelInfo && len(d.FaultCodes) == 0 {
			details = append(details, fmt.Sprintf("device %d health=%d, fault code list is empty", d.ID, d.Health))
		}
		if level != consts.LevelInfo {
			devices = append(devices, strconv.Itoa(d.ID))
		}
		if consts.LevelPriority[level] > consts.LevelPriority[highest] {
			highest = level
		}
	}
	if highest != consts.LevelInfo {
		r.Status = consts.StatusAbnormal
		r.Level = highest
		r.Device = strings.Join(devices, ",")
		r.Detail = strings.Join(details, "; ")
	}
	return r, nil
}
