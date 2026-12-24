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
func parseSpeed(data []byte) (SpeedInfo, error) {
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "|") {
			continue
		}
		f := tableFields(line)
		if len(f) < 7 {
			continue
		}
		device, e1 := strconv.Atoi(f[0])
		if e1 != nil {
			continue
		}
		udie, e2 := strconv.Atoi(f[1])
		port, e3 := strconv.Atoi(f[2])
		speed, e4 := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(f[3], "G")))
		cap, e5 := parseWidth(f[4])
		width, e6 := parseWidth(f[5])
		if e1 != nil || e2 != nil || e3 != nil || e4 != nil || e5 != nil || e6 != nil {
			return SpeedInfo{}, fmt.Errorf("parse hccn speed row %q", line)
		}
		return SpeedInfo{Device: device, UDie: udie, Port: port, SpeedGbps: speed, CapWidth: cap, Width: width, Status: f[6]}, nil
	}
	return SpeedInfo{}, fmt.Errorf("hccn speed table not found")
}
func parseWidth(s string) (int, error) {
	s = strings.TrimSpace(strings.TrimPrefix(s, "X"))
	return strconv.Atoi(s)
}
