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
	"encoding/json"
	"time"
)

type PortKey struct{ Device, UDie, Port int }
type PortSnapshot struct {
	Key              PortKey `json:"key"`
	Mode             int     `json:"mode"`
	LinkStatus       string  `json:"link_status,omitempty"`
	SpeedAbilityGbps int     `json:"speed_ability_gbps,omitempty"`
	SpeedGbps        int     `json:"speed_gbps,omitempty"`
	CapWidth         int     `json:"cap_width,omitempty"`
	Width            int     `json:"width,omitempty"`
	SpeedStatus      string  `json:"speed_status,omitempty"`
	// SpeedCached is true when the speed fields were carried forward from the
	// last successful slow sweep rather than read in this round.
	SpeedCached  bool              `json:"speed_cached,omitempty"`
	Counters     map[string]uint64 `json:"counters,omitempty"`
	CounterDelta map[string]uint64 `json:"counter_delta,omitempty"`
}
type HostPortSnapshot struct {
	Name, State, PhysState, Rate, LinkLayer, Netdev string `json:",omitempty"`
	OperState                                       string `json:"oper_state,omitempty"`
	// RateGbps is the speed parsed from the sysfs Rate string (0 when unknown).
	RateGbps     int               `json:"rate_gbps,omitempty"`
	Counters     map[string]uint64 `json:"counters,omitempty"`
	CounterDelta map[string]uint64 `json:"counter_delta,omitempty"`
}
type DeviceSnapshot struct {
	ID         int      `json:"id"`
	PortCount  int      `json:"port_count"`
	PortListOK bool     `json:"port_list_ok"`
	DevInfoOK  bool     `json:"dev_info_ok"`
	Errors     []string `json:"errors,omitempty"`
}

// CollectionState is the aggregate state of one collection source. Success
// is false only when every enumerated entity failed (all-fail rule); when
// some but not all failed, Success stays true and Partial is set with
// PartialErrors counting the failed entities, so a single-card read failure
// is visible without flipping the source to failed (design §10 "部分失败记 0").
type CollectionState struct {
	Success       bool      `json:"success"`
	Error         string    `json:"error,omitempty"`
	LastSuccess   time.Time `json:"last_success,omitempty"`
	Partial       bool      `json:"partial,omitempty"`
	PartialErrors int       `json:"partial_errors,omitempty"`
}
type Snapshot struct {
	Time        time.Time          `json:"time"`
	Stale       bool               `json:"stale"`
	StaleRounds int                `json:"stale_rounds"`
	Devices     []DeviceSnapshot   `json:"devices"`
	Ports       []PortSnapshot     `json:"ports"`
	HostPorts   []HostPortSnapshot `json:"host_ports"`
	// NetworkDriver / NetworkFirmware come from hccn_tool -g -version, read
	// once per round and report-only (design §5.3): a failed read leaves both
	// empty and never fails a collection source. Not exported as a metric.
	NetworkDriver   string                     `json:"network_driver_version,omitempty"`
	NetworkFirmware string                     `json:"network_firmware_version,omitempty"`
	Collection      map[string]CollectionState `json:"collection"`
}

func (s *Snapshot) JSON() (string, error) { data, err := json.Marshal(s); return string(data), err }
