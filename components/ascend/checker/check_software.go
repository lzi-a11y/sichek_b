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
	"strings"
	"sync"

	"github.com/scitix/sichek/components/ascend/collector"
	"github.com/scitix/sichek/components/ascend/config"
	"github.com/scitix/sichek/components/common"
	"github.com/scitix/sichek/consts"
	"github.com/sirupsen/logrus"
)

type softwareChecker struct {
	spec   *config.AscendSpec
	warnMu sync.Mutex
	// warned remembers, per version kind, the last malformed spec value that
	// was logged so a persistent typo in the spec does not log on every tick.
	warned map[string]string
}

// warnSpecOnce logs a malformed spec value at Warn level at most once per
// distinct value per kind. A changed value logs again.
func (c *softwareChecker) warnSpecOnce(kind, specVal, reason string) {
	c.warnMu.Lock()
	defer c.warnMu.Unlock()
	if c.warned == nil {
		c.warned = map[string]string{}
	}
	if c.warned[kind] == specVal {
		return
	}
	c.warned[kind] = specVal
	logrus.WithFields(logrus.Fields{"component": "ascend", "checker": "software"}).
		Warnf("%s spec value %q is not comparable: %s", kind, specVal, reason)
}

func (c *softwareChecker) Name() string { return "software" }

// parseVersionSpec extracts the baseline version from a spec string. Only a
// leading ">=" or a bare version are supported; any other operator character
// is a spec configuration error, reported as an error and never as a node
// issue.
func parseVersionSpec(spec string) (string, error) {
	spec = strings.TrimSpace(spec)
	version := strings.TrimPrefix(spec, ">=")
	version = strings.TrimSpace(version)
	if version != "" && strings.ContainsAny(version[:1], "<>=!*~") {
		return "", fmt.Errorf("unsupported version operator in spec %q", spec)
	}
	if version == "" {
		return "", fmt.Errorf("empty version spec %q", spec)
	}
	// The body itself must be a well-formed version. A malformed body such as
	// "25..1" or "25.1.rc3.2-20250101" is a spec configuration error and must
	// not be reported as a node issue.
	if _, err := parseAscendVersion(version); err != nil {
		return "", fmt.Errorf("malformed version in spec %q: %w", spec, err)
	}
	return version, nil
}

func (c *softwareChecker) Check(_ context.Context, data any) (*common.CheckerResult, error) {
	s, ok := data.(*collector.Snapshot)
	if !ok {
		return nil, fmt.Errorf("expected ascend snapshot")
	}
	r := normal("software", "NPUSoftwareVersionLow")
	wantDriver := ""
	wantFirmware := ""
	if c.spec != nil {
		wantDriver = c.spec.DriverVersion
		wantFirmware = c.spec.FirmwareVersion
	}
	var details, versionErrs []string
	for _, ve := range s.VersionErrors {
		versionErrs = append(versionErrs, fmt.Sprintf("%s: %s", ve.Field, ve.Error))
	}
	curr := []string{}
	if s.DriverVersion != "" {
		curr = append(curr, s.DriverVersion)
	}
	if s.Firmware != nil && *s.Firmware != "" {
		curr = append(curr, *s.Firmware)
	}
	specParts := []string{}
	if wantDriver != "" {
		specParts = append(specParts, wantDriver)
	}
	if wantFirmware != "" {
		specParts = append(specParts, wantFirmware)
	}
	r.Curr = strings.Join(curr, ",")
	r.Spec = strings.Join(specParts, ",")
	level := consts.LevelInfo
	judge := func(kind, have, want string) {
		if want == "" {
			// No baseline configured: observe only. An unreadable value with no
			// baseline cannot be judged and must not warn every round.
			if have == "" {
				details = append(details, kind+" version unreadable (no spec baseline configured)")
			}
			return
		}
		wantVersion, err := parseVersionSpec(want)
		if err != nil {
			c.warnSpecOnce(kind, want, err.Error())
			details = append(details, fmt.Sprintf("%s spec value %q is not comparable: %v", kind, want, err))
			return
		}
		if have == "" {
			level = consts.LevelWarning
			details = append(details, kind+" version unreadable")
			return
		}
		cmp, err := compareAscendVersion(have, wantVersion)
		if err != nil {
			level = consts.LevelWarning
			details = append(details, fmt.Sprintf("%s version %q not comparable with spec %q: %v", kind, have, want, err))
			return
		}
		if cmp < 0 {
			level = consts.LevelWarning
			details = append(details, fmt.Sprintf("%s version %s is lower than spec %s", kind, have, want))
		}
	}
	judge("driver", s.DriverVersion, wantDriver)
	judge("firmware", derefString(s.Firmware), wantFirmware)
	if level == consts.LevelWarning {
		if len(versionErrs) > 0 {
			details = append(details, strings.Join(versionErrs, "; "))
		}
		details = append(details, fmt.Sprintf("raw driver=%q firmware=%q", s.DriverVersion, derefString(s.Firmware)))
	}
	if level != consts.LevelInfo {
		r.Status = consts.StatusAbnormal
		r.Level = level
		r.Suggestion = "check DCMI firmware/driver versions and update to the spec baseline"
	}
	r.Detail = strings.Join(details, "; ")
	return r, nil
}
