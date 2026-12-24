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

	"github.com/scitix/sichek/components/ascend/collector"
	"github.com/scitix/sichek/components/common"
	"github.com/scitix/sichek/consts"
)

type collectChecker struct{}

func (*collectChecker) Name() string { return "collect" }
func (*collectChecker) Check(_ context.Context, data any) (*common.CheckerResult, error) {
	s, ok := data.(*collector.Snapshot)
	if !ok {
		return nil, fmt.Errorf("expected ascend snapshot")
	}
	r := normal("collect", "NPUCollectionFailed")
	if s.Stale {
		if s.StaleRounds > 3 {
			r.Status = consts.StatusAbnormal
			r.Level = consts.LevelCritical
			r.Detail = fmt.Sprintf("collector returned a stale snapshot for %d rounds", s.StaleRounds)
			return r, nil
		}
		r.Detail = fmt.Sprintf("stale for %d rounds", s.StaleRounds)
		return r, nil
	}
	for _, source := range []string{"inventory", "health", "fault", "ecc", "telemetry"} {
		state, ok := s.Collection[source]
		if ok && !state.Success {
			r.Status = consts.StatusAbnormal
			r.Level = consts.LevelCritical
			r.Detail = source + ": " + state.Error
			return r, nil
		}
	}
	for _, source := range []string{"inventory", "health", "fault", "ecc", "telemetry"} {
		if state, ok := s.Collection[source]; ok && !state.Success {
			r.Status = consts.StatusAbnormal
			r.Level = consts.LevelCritical
			r.Detail = source + ": " + state.Error
			return r, nil
		}
	}
	for source, state := range s.Collection {
		if !state.Success {
			r.Status = consts.StatusAbnormal
			r.Level = consts.LevelCritical
			r.Detail = source + ": " + state.Error
			return r, nil
		}
	}
	// Partial failures (some devices, not all) stay Info: they are recorded in
	// Detail for the annotation, without turning the group into a failure.
	if detail := partialDetail(s.Collection); detail != "" {
		r.Detail = detail
	}
	return r, nil
}

// partialDetail lists the sources that had some but not all entities fail.
func partialDetail(collection map[string]collector.CollectionState) string {
	parts := ""
	for _, source := range []string{"inventory", "health", "fault", "ecc", "telemetry"} {
		state, ok := collection[source]
		if ok && state.Partial {
			if parts != "" {
				parts += ", "
			}
			parts += fmt.Sprintf("%s %d", source, state.PartialErrors)
		}
	}
	if parts == "" {
		return ""
	}
	return "partial read failures: " + parts
}
