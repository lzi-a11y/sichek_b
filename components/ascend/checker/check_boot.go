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
	"github.com/scitix/sichek/components/common"
	"github.com/scitix/sichek/consts"
)

type bootChecker struct{}

func (*bootChecker) Name() string { return "boot" }
func (*bootChecker) Check(_ context.Context, data any) (*common.CheckerResult, error) {
	s, ok := data.(*collector.Snapshot)
	if !ok {
		return nil, fmt.Errorf("expected ascend snapshot")
	}
	r := normal("boot", "NPUBootIncomplete")
	for _, d := range s.Devices {
		if d.BootStatus != nil && *d.BootStatus != 3 && *d.BootStatus != 16 {
			r.Status = consts.StatusAbnormal
			r.Level = consts.LevelCritical
			r.Device = strconv.Itoa(d.ID)
			r.Curr = strconv.Itoa(int(*d.BootStatus))
			return r, nil
		}
	}
	return r, nil
}
