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
type FieldError struct {
	Field string `json:"field"`
	Error string `json:"error"`
}
type FaultCode struct {
	Code        uint64 `json:"code"`
	Description string `json:"description,omitempty"`
}
type DeviceSnapshot struct {
	ID          int      `json:"id"`
	Health      uint32   `json:"health"`
	HealthOK    bool     `json:"health_ok"`
	Temperature *int     `json:"temperature_celsius,omitempty"`
	Power       *float32 `json:"power_watts,omitempty"`
	Voltage     *float32 `json:"voltage_volts,omitempty"`
	HBM         *dcmiHBM `json:"hbm,omitempty"`
	ECC         *dcmiECC `json:"ecc,omitempty"`
	BootStatus  *uint32  `json:"boot_status,omitempty"`
	// Utilization is report-only (spec §5.1 "只上报"): a read failure is
	// recorded in Errors but never decides a collection source's state.
	Utilization *dcmiUtil    `json:"utilization,omitempty"`
	FaultCodes  []FaultCode  `json:"fault_codes,omitempty"`
	Errors      []FieldError `json:"errors,omitempty"`
}
type dcmiHBM struct {
	TotalMiB             uint64 `json:"total_mib"`
	UsedMiB              uint64 `json:"used_mib"`
	TemperatureCelsius   int    `json:"temperature_celsius"`
	BandwidthUtilization uint32 `json:"bandwidth_utilization"`
}
type dcmiUtil struct {
	AIC    uint32 `json:"aic"`
	AIV    uint32 `json:"aiv"`
	AICore uint32 `json:"aicore"`
	NPU    uint32 `json:"npu"`
}
type dcmiECC struct {
	Enabled                bool   `json:"enabled"`
	SingleBit              uint32 `json:"single_bit"`
	DoubleBit              uint32 `json:"double_bit"`
	TotalSingleBit         uint32 `json:"total_single_bit"`
	TotalDoubleBit         uint32 `json:"total_double_bit"`
	SingleBitIsolatedPages uint32 `json:"single_bit_isolated_pages"`
	DoubleBitIsolatedPages uint32 `json:"double_bit_isolated_pages"`
}

// ECCDelta records the change in HBM ECC counters for one device since the
// previous collection round. Baseline is true on the first sample for a device.
type ECCDelta struct {
	Device                      int   `json:"device"`
	TotalSingleBitDelta         int64 `json:"total_single_bit_delta"`
	TotalDoubleBitDelta         int64 `json:"total_double_bit_delta"`
	DoubleBitIsolatedPagesDelta int64 `json:"double_bit_isolated_pages_delta"`
	Baseline                    bool  `json:"baseline"`
}
type Snapshot struct {
	Time               time.Time `json:"time"`
	Stale              bool      `json:"stale"`
	StaleRounds        int       `json:"stale_rounds"`
	DeviceCount        int       `json:"device_count"`
	ExpectedCount      int       `json:"device_count_expected"`
	DeviceLostEvidence bool      `json:"device_lost_evidence"`
	Firmware           *string   `json:"firmware_version,omitempty"`
	DriverVersion      string    `json:"driver_version,omitempty"`
	DCMIVersion        string    `json:"dcmi_version,omitempty"`
	// DriverHealth is the get_driver_health value, report-only (design §5.1):
	// a failed read leaves it nil and never fails a collection source.
	DriverHealth  *uint32                    `json:"driver_health,omitempty"`
	Devices       []DeviceSnapshot           `json:"devices"`
	ECCDelta      []ECCDelta                 `json:"ecc_delta,omitempty"`
	VersionErrors []FieldError               `json:"version_errors,omitempty"`
	Collection    map[string]CollectionState `json:"collection"`
}

func (s *Snapshot) JSON() (string, error) { data, err := json.Marshal(s); return string(data), err }
