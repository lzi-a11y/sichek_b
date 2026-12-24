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
// Package faultcode maps Ascend device fault codes to severity levels.
//
// The embedded faultCode.json is copied verbatim from mind-cluster
// (Ascend/mind-cluster@ce7dc9f, Apache-2.0): 821 codes in 8 groups,
// sha256 80c5f2e964be372009f397420017d2cc9ed5b03a910ae61e795b53f5ad8993e5.
package faultcode

import (
	"embed"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/scitix/sichek/consts"
)

//go:embed faultCode.json
var faultCodeFS embed.FS

type Info struct {
	Code        uint64
	Level       string
	Group       string
	Description string
}

var table map[uint64]Info

func init() {
	data, err := faultCodeFS.ReadFile("faultCode.json")
	if err != nil {
		panic(err)
	}
	var groups map[string][]string
	if err = json.Unmarshal(data, &groups); err != nil {
		panic(err)
	}
	table = map[uint64]Info{}
	for group, codes := range groups {
		level := levelForGroup(group)
		for _, raw := range codes {
			code, err := parse(raw)
			if err != nil {
				continue
			}
			table[code] = Info{Code: code, Level: level, Group: group}
		}
	}
}
func parse(raw string) (uint64, error) {
	raw = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(raw, "0x"), "0X"))
	return strconv.ParseUint(raw, 16, 64)
}
func levelForGroup(group string) string {
	switch group {
	case "RestartNPUCodes", "RestartBusinessCodes", "RestartRequestCodes":
		return consts.LevelFatal
	case "SeparateNPUCodes", "PreSeparateNPUCodes", "FreeRestartNPUCodes":
		return consts.LevelCritical
	case "SubHealthFaultCodes":
		return consts.LevelWarning
	default:
		return consts.LevelInfo
	}
}
func Lookup(code uint64, overrides map[string]string) (Info, bool) {
	if level, ok := overrides[fmt.Sprintf("0x%X", code)]; ok {
		return Info{Code: code, Level: level, Group: "override"}, true
	}
	if level, ok := overrides[strings.ToLower(fmt.Sprintf("0x%X", code))]; ok {
		return Info{Code: code, Level: level, Group: "override"}, true
	}
	if code == 0x40F84E00 {
		return Info{Code: code, Level: consts.LevelFatal, Group: "device_not_ready"}, true
	}
	info, ok := table[code]
	if ok {
		return info, true
	}
	return Info{Code: code, Level: consts.LevelCritical, Group: "unknown"}, false
}
