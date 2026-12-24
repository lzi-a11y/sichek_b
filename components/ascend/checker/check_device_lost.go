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

	"github.com/scitix/sichek/components/ascend/collector"
	"github.com/scitix/sichek/components/ascend/config"
	"github.com/scitix/sichek/components/common"
	"github.com/scitix/sichek/consts"
)

type deviceLostChecker struct {
	spec       *config.AscendSpec
	sysfsCount func(*collector.Snapshot) (int, error)
}

func NewDeviceLostChecker(spec *config.AscendSpec, sysfsCount func(*collector.Snapshot) (int, error)) common.Checker {
	return &deviceLostChecker{spec: spec, sysfsCount: sysfsCount}
}
func (c *deviceLostChecker) Name() string { return "device_lost" }
func (c *deviceLostChecker) Check(_ context.Context, data any) (*common.CheckerResult, error) {
	s, ok := data.(*collector.Snapshot)
	if !ok {
		return nil, fmt.Errorf("expected ascend snapshot")
	}
	expected := c.spec.DeviceCount
	if expected == 0 {
		expected = s.ExpectedCount
	}
	fewer := expected > 0 && s.DeviceCount < expected
	sysfsObserved := 0
	sysfsErr := fmt.Errorf("sysfs counter not configured")
	sysfsFewer := false
	if c.sysfsCount != nil {
		sysfsObserved, sysfsErr = c.sysfsCount(s)
		sysfsFewer = sysfsErr == nil && sysfsObserved < expected
	}
	lost := s.DeviceLostEvidence || (fewer && sysfsFewer)
	r := normal(c.Name(), "NPUDeviceLost")
	if lost {
		r.Status = consts.StatusAbnormal
		// Critical per design §6.1; the dropped-card fault code 0x40F84E00
		// stays Fatal (design §13 open question).
		r.Level = consts.LevelCritical
		r.Spec = strconv.Itoa(expected)
		r.Curr = strconv.Itoa(s.DeviceCount)
		r.Detail = fmt.Sprintf("expected %d devices, found %d", expected, s.DeviceCount)
		r.Device = "node"
		return r, nil
	}
	// DCMI reports fewer devices than expected, but sysfs disagrees or could
	// not be read: the cards are present (or unverified) so this is a
	// collection failure, not a dropped card. Never let it pass as healthy.
	if fewer {
		r.ErrorName = "NPUCollectionFailed"
		r.Status = consts.StatusAbnormal
		r.Level = consts.LevelCritical
		r.Spec = strconv.Itoa(expected)
		r.Curr = strconv.Itoa(s.DeviceCount)
		if sysfsErr != nil {
			r.Detail = fmt.Sprintf("DCMI reports %d of %d devices but sysfs could not be verified: %v", s.DeviceCount, expected, sysfsErr)
		} else {
			r.Detail = fmt.Sprintf("DCMI reports %d of %d devices while sysfs shows %d; DCMI enumeration is unreliable", s.DeviceCount, expected, sysfsObserved)
		}
		r.Device = "node"
	}
	return r, nil
}
