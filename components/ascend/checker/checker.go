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
	"github.com/scitix/sichek/components/ascend/collector"
	"github.com/scitix/sichek/components/ascend/config"
	"github.com/scitix/sichek/components/common"
	"github.com/scitix/sichek/consts"
	"github.com/scitix/sichek/pkg/ascend/sysfs"
)

func normal(name, errorName string) *common.CheckerResult {
	return &common.CheckerResult{Name: name, ErrorName: errorName, Status: consts.StatusNormal, Level: consts.LevelInfo}
}

// NewCheckers builds the checker list, dropping any checker whose Name() is in
// ignored. Unknown names are ignored (same semantics as components/ovs).
func NewCheckers(spec *config.AscendSpec, ignored []string) []common.Checker {
	sysfsCount := func(*collector.Snapshot) (int, error) { return sysfs.NewReader("").DavinciCount() }
	all := []common.Checker{
		NewDeviceLostChecker(spec, sysfsCount),
		NewFaultCodeChecker(spec.FaultCodeOverrides),
		&temperatureChecker{spec: spec},
		&powerVoltageChecker{spec: spec},
		&hbmECCChecker{spec: spec},
		&softwareChecker{spec: spec},
		&bootChecker{},
		&collectChecker{},
	}
	skip := make(map[string]bool, len(ignored))
	for _, name := range ignored {
		skip[name] = true
	}
	active := make([]common.Checker, 0, len(all))
	for _, chk := range all {
		if !skip[chk.Name()] {
			active = append(active, chk)
		}
	}
	return active
}
