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
package hccn

import (
	"fmt"
	"strconv"
	"strings"
)

func tableFields(line string) []string {
	parts := strings.Split(line, "|")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
func parseDevInfo(data []byte, device int) ([]LinkInfo, error) {
	lines := strings.Split(string(data), "\n")
	header := false
	out := make([]LinkInfo, 0)
	for _, line := range lines {
		if strings.Contains(line, "UDie ID") && strings.Contains(line, "Link Status") {
			header = true
			continue
		}
		if !header {
			continue
		}
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "+") {
			continue
		}
		if !strings.HasPrefix(trimmed, "|") {
			break
		}
		f := tableFields(line)
		if len(f) < 6 {
			continue
		}
		udie, e1 := strconv.Atoi(f[0])
		port, e2 := strconv.Atoi(f[1])
		speed, e3 := strconv.Atoi(f[2])
		if e1 != nil || e2 != nil || e3 != nil {
			if len(out) > 0 {
				break
			}
			return nil, fmt.Errorf("parse hccn dev_info row %q", line)
		}
		out = append(out, LinkInfo{Device: device, UDie: udie, Port: port, SpeedAbilityGbps: speed, PortType: f[3], LinkStatus: f[4], MediaType: f[5]})
	}
	if !header {
		return nil, fmt.Errorf("hccn dev_info table not found")
	}
	return out, nil
}
func parseSpeed(data []byte, device, udie, port int) (SpeedInfo, error) {
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "|") {
			continue
		}
		f := tableFields(line)
		if len(f) < 7 {
			continue
		}
		rowDevice, e1 := strconv.Atoi(f[0])
		rowUDie, e2 := strconv.Atoi(f[1])
		rowPort, e3 := strconv.Atoi(f[2])
		if e1 != nil || e2 != nil || e3 != nil {
			// Header or malformed row: skip it and keep scanning.
			continue
		}
		if rowDevice != device || rowUDie != udie || rowPort != port {
			continue
		}
		speed, e4 := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(f[3], "G")))
		cap, e5 := parseWidth(f[4])
		width, e6 := parseWidth(f[5])
		if e4 != nil || e5 != nil || e6 != nil {
			return SpeedInfo{}, fmt.Errorf("parse hccn speed row %q", line)
		}
		return SpeedInfo{Device: rowDevice, UDie: rowUDie, Port: rowPort, SpeedGbps: speed, CapWidth: cap, Width: width, Status: f[6]}, nil
	}
	return SpeedInfo{}, fmt.Errorf("hccn speed row for device %d udie %d port %d not found", device, udie, port)
}
func parseWidth(s string) (int, error) {
	s = strings.TrimSpace(strings.TrimPrefix(s, "X"))
	return strconv.Atoi(s)
}
