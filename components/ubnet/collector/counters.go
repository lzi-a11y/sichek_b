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
package collector

import (
	"strconv"
	"strings"
)

// nicCounterSubstrings is the single source of truth for which `ethtool -S`
// counters are kept. A counter is kept when its lower-cased name contains any
// of these. It mirrors the rule already applied by ethtool.ParseStats, so on
// real data the collector filter is a no-op; it guards against a stats source
// that hands over unfiltered counters (fakes, a future reader).
var nicCounterSubstrings = []string{
	"crc", "err", "drop", "pause", "pfc", "discard", "fifo", "miss", "timeout", "reset", "flap", "down",
}

// JudgedNICFields are the NIC counters the ub_nic checker judges. They are a
// subset of what KeepNICCounter keeps (asserted by the ubnet checker tests);
// the list lives here so the collector filter, the nic_counter metric and the
// checker share one source of truth.
var JudgedNICFields = []string{
	"rx_errors",
	"tx_errors",
	"rx_crc_errors",
	"rx_missed_errors",
	"rx_frame_errors",
	"rx_fifo_errors",
	"rx_length_errors",
	"rx_over_errors",
	"mac_rx_fcs_err_pkt_num",
	"mac_rx_sym_err_pkt_num",
	"mac_tx_err_all_pkt_num",
	"netdev_tx_timeout",
	"link_down_events_phy",
}

// KeepNICCounter reports whether an `ethtool -S` counter name belongs to the
// error class that is exported to Prometheus and stored in the snapshot.
// Traffic counters (rx_bytes, tx_packets, ...) are rejected.
func KeepNICCounter(name string) bool {
	lower := strings.ToLower(name)
	for _, sub := range nicCounterSubstrings {
		if strings.Contains(lower, sub) {
			return true
		}
	}
	return false
}

// filterNICCounters returns a copy of in holding only the kept counters.
func filterNICCounters(in map[string]uint64) map[string]uint64 {
	out := make(map[string]uint64, len(in))
	for k, v := range in {
		if KeepNICCounter(k) {
			out[k] = v
		}
	}
	return out
}

// ParseRateGbps parses a sysfs `rate` string such as "400 Gb/sec (8X HDR)",
// "400 Gb/sec", "200Gb/sec" or "100 Gb/sec (4X FDR)". It returns the leading
// integer and true when the unit is Gb/sec or Gb/s (case-insensitive) and
// anything after the unit is either nothing or a parenthesised annotation.
// Empty input, garbage and other units (Mb/sec) are rejected.
func ParseRateGbps(rate string) (int, bool) {
	s := strings.TrimSpace(rate)
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 {
		return 0, false
	}
	value, err := strconv.Atoi(s[:i])
	if err != nil {
		return 0, false
	}
	rest := strings.TrimSpace(s[i:])
	if rest == "" {
		return 0, false
	}
	end := len(rest)
	if j := strings.IndexFunc(rest, func(r rune) bool { return r == ' ' || r == '\t' || r == '(' }); j >= 0 {
		end = j
	}
	switch strings.ToLower(rest[:end]) {
	case "gb/sec", "gb/s":
	default:
		return 0, false
	}
	annotation := strings.TrimSpace(rest[end:])
	if annotation != "" && !strings.HasPrefix(annotation, "(") {
		return 0, false
	}
	return value, true
}
