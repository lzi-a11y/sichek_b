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

type hbmECCChecker struct{ spec *config.AscendSpec }

func (c *hbmECCChecker) Name() string { return "hbm_ecc" }

func (c *hbmECCChecker) Check(_ context.Context, data any) (*common.CheckerResult, error) {
	s, ok := data.(*collector.Snapshot)
	if !ok {
		return nil, fmt.Errorf("expected ascend snapshot")
	}
	r := normal("hbm_ecc", "NPUHBMECCError")
	level := consts.LevelInfo
	var devices, details []string
	for _, delta := range s.ECCDelta {
		if delta.Baseline {
			continue
		}
		devLevel := consts.LevelInfo
		if delta.TotalDoubleBitDelta > 0 || delta.DoubleBitIsolatedPagesDelta > 0 {
			devLevel = consts.LevelCritical
			details = append(details, fmt.Sprintf("device %d double-bit ECC delta %d, isolated pages delta %d", delta.Device, delta.TotalDoubleBitDelta, delta.DoubleBitIsolatedPagesDelta))
		} else if c.spec != nil && c.spec.HBMECC.SingleBitDeltaPerInterval > 0 && uint64(delta.TotalSingleBitDelta) > c.spec.HBMECC.SingleBitDeltaPerInterval {
			devLevel = consts.LevelWarning
			details = append(details, fmt.Sprintf("device %d single-bit ECC delta %d > %d", delta.Device, delta.TotalSingleBitDelta, c.spec.HBMECC.SingleBitDeltaPerInterval))
		}
		if devLevel == consts.LevelInfo {
			continue
		}
		devices = append(devices, strconv.Itoa(delta.Device))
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
