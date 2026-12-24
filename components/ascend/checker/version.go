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
	"fmt"
	"strconv"
	"strings"
)

// compareAscendVersion compares two Ascend software version strings and returns
// -1 if have < want, 0 if equal, 1 if have > want. Each dot-separated segment
// is a numeric prefix plus an optional pre-release tag, ordered
// dev < alpha < beta < rc < release (a plain numeric segment is a release).
func compareAscendVersion(have, want string) (int, error) {
	hv, err := parseAscendVersion(have)
	if err != nil {
		return 0, err
	}
	wv, err := parseAscendVersion(want)
	if err != nil {
		return 0, err
	}
	n := len(hv)
	if len(wv) > n {
		n = len(wv)
	}
	// A missing trailing segment is a released zero, not a "dev" zero, so
	// 25.1 == 25.1.0 while 25.1.rc3 < 25.1.rc3.2.
	zero := ascendSegment{num: 0, rank: ascendReleaseRank}
	for i := 0; i < n; i++ {
		a, b := zero, zero
		if i < len(hv) {
			a = hv[i]
		}
		if i < len(wv) {
			b = wv[i]
		}
		// Release ordering dominates the segment number: any release beats any
		// pre-release at the same segment (25.1.rc4.1 < 25.1.0), and within the
		// same tag the numbers order the candidates (rc3 < rc4).
		if a.rank != b.rank {
			if a.rank < b.rank {
				return -1, nil
			}
			return 1, nil
		}
		if a.num != b.num {
			if a.num < b.num {
				return -1, nil
			}
			return 1, nil
		}
	}
	return 0, nil
}

type ascendSegment struct {
	num  int
	rank int
}

func parseAscendVersion(v string) ([]ascendSegment, error) {
	v = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(v), "v"))
	if v == "" {
		return nil, fmt.Errorf("empty version")
	}
	parts := strings.Split(v, ".")
	out := make([]ascendSegment, 0, len(parts))
	for _, p := range parts {
		lower := strings.ToLower(p)
		digits, tag := lower, ""
		// Numeric prefix form ("3rc") and pre-release prefix form ("rc3") are
		// both accepted; the real driver reports 25.1.rc3.2.
		i := 0
		for i < len(lower) && lower[i] >= '0' && lower[i] <= '9' {
			i++
		}
		if i > 0 {
			digits, tag = lower[:i], lower[i:]
		} else {
			j := 0
			for j < len(lower) && lower[j] >= 'a' && lower[j] <= 'z' {
				j++
			}
			if j == 0 || j == len(lower) {
				return nil, fmt.Errorf("invalid version segment %q", p)
			}
			tag, digits = lower[:j], lower[j:]
		}
		num, err := strconv.Atoi(digits)
		if err != nil {
			return nil, fmt.Errorf("invalid version segment %q: %w", p, err)
		}
		rank, ok := ascendTagRank(tag)
		if !ok {
			return nil, fmt.Errorf("unknown version tag %q", tag)
		}
		out = append(out, ascendSegment{num: num, rank: rank})
	}
	return out, nil
}

const ascendReleaseRank = 5

func ascendTagRank(tag string) (int, bool) {
	switch tag {
	case "":
		return ascendReleaseRank, true
	case "dev":
		return 0, true
	case "alpha":
		return 1, true
	case "beta":
		return 2, true
	case "rc":
		return 3, true
	default:
		return 0, false
	}
}

func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
