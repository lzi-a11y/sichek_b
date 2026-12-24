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
package dcmi

import (
	"fmt"
	"strings"
)

type Mock struct {
	Errors                map[string]error
	IDs                   []int
	HealthByID            map[int]uint32
	ErrorsByID            map[int][]uint64
	TemperatureByID       map[int]int
	PowerByID             map[int]float32
	HBMByID               map[int]HBMInfo
	ECCByID               map[int]ECCInfo
	PortsByID             map[int][]PortInfo
	ComponentVersionsByID map[int]string
	StatsByKey            map[string]PortPktStats
	StatsCountersByKey    map[string]map[string]uint64
	MultiUtilByID         map[int]UtilizationInfo
	// BootByID overrides the boot status per device; when the map has no entry
	// (or is nil) BootStatus returns 16, the value the other tests rely on.
	BootByID map[int]uint32
	// DriverHealthValue is returned by DriverHealth; Errors["driver_health"]
	// makes it fail.
	DriverHealthValue uint32
}

func (m *Mock) Init() error                { return nil }
func (m *Mock) Close()                     {}
func (m *Mock) DeviceList() ([]int, error) { return append([]int(nil), m.IDs...), nil }
func (m *Mock) Health(id int) (uint32, error) {
	return m.HealthByID[id], m.Errors[fmt.Sprintf("health:%d", id)]
}
func (m *Mock) ErrorCodes(id int) ([]uint64, error) {
	return append([]uint64(nil), m.ErrorsByID[id]...), m.Errors[fmt.Sprintf("error_codes:%d", id)]
}
func (m *Mock) ErrorInfo(int, uint64) (string, error) { return "", nil }
func (m *Mock) Temperature(id int) (int, error) {
	return m.TemperatureByID[id], m.Errors[fmt.Sprintf("temperature:%d", id)]
}
func (m *Mock) Power(id int) (float32, error) {
	return m.PowerByID[id], m.Errors[fmt.Sprintf("power:%d", id)]
}
func (m *Mock) Voltage(int) (float32, error) { return 0, nil }
func (m *Mock) HBM(id int) (HBMInfo, error) {
	return m.HBMByID[id], m.Errors[fmt.Sprintf("hbm:%d", id)]
}
func (m *Mock) ECC(id int) (ECCInfo, error) {
	return m.ECCByID[id], m.Errors[fmt.Sprintf("ecc:%d", id)]
}
func (m *Mock) MultiUtil(id int) (UtilizationInfo, error) {
	return m.MultiUtilByID[id], m.Errors[fmt.Sprintf("multi_util:%d", id)]
}
func (m *Mock) BootStatus(id int) (uint32, error) {
	if err := m.Errors[fmt.Sprintf("boot_status:%d", id)]; err != nil {
		return 0, err
	}
	if v, ok := m.BootByID[id]; ok {
		return v, nil
	}
	return 16, nil
}
func (m *Mock) PortList(id int) ([]PortInfo, error) {
	if err := m.Errors[fmt.Sprintf("port_list:%d", id)]; err != nil {
		return nil, err
	}
	return append([]PortInfo(nil), m.PortsByID[id]...), nil
}
func (m *Mock) PortPktStats(id, udie, port int) (PortPktStats, error) {
	key := fmt.Sprintf("%d/%d/%d", id, udie, port)
	if err := m.Errors[fmt.Sprintf("port_pkt_stats:%s", key)]; err != nil {
		return PortPktStats{}, err
	}
	stats := m.StatsByKey[key]
	if counters, ok := m.StatsCountersByKey[key]; ok {
		stats.Counters = counters
	}
	return stats, nil
}
func (m *Mock) DriverHealth() (uint32, error) {
	if err := m.Errors["driver_health"]; err != nil {
		return 0, err
	}
	return m.DriverHealthValue, nil
}
func (m *Mock) Versions() (Versions, error) { return Versions{}, nil }
func (m *Mock) ComponentVersion(id, typ int) (string, error) {
	v := strings.TrimSpace(strings.TrimRight(m.ComponentVersionsByID[id], "\x00"))
	return v, m.Errors[fmt.Sprintf("component_version:%d", id)]
}
