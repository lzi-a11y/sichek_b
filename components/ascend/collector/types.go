package collector

import (
	"encoding/json"
	"time"
)

type CollectionState struct {
	Success     bool      `json:"success"`
	Error       string    `json:"error,omitempty"`
	LastSuccess time.Time `json:"last_success,omitempty"`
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
	ID          int          `json:"id"`
	Health      uint32       `json:"health"`
	Temperature *int         `json:"temperature_celsius,omitempty"`
	Power       *float32     `json:"power_watts,omitempty"`
	Voltage     *float32     `json:"voltage_volts,omitempty"`
	HBM         *dcmiHBM     `json:"hbm,omitempty"`
	ECC         *dcmiECC     `json:"ecc,omitempty"`
	BootStatus  *uint32      `json:"boot_status,omitempty"`
	FaultCodes  []FaultCode  `json:"fault_codes,omitempty"`
	Errors      []FieldError `json:"errors,omitempty"`
}
type dcmiHBM struct {
	TotalMiB             uint64 `json:"total_mib"`
	UsedMiB              uint64 `json:"used_mib"`
	TemperatureCelsius   int    `json:"temperature_celsius"`
	BandwidthUtilization uint32 `json:"bandwidth_utilization"`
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
type Snapshot struct {
	Time               time.Time                  `json:"time"`
	Stale              bool                       `json:"stale"`
	DeviceCount        int                        `json:"device_count"`
	ExpectedCount      int                        `json:"device_count_expected"`
	DeviceLostEvidence bool                       `json:"device_lost_evidence"`
	Devices            []DeviceSnapshot           `json:"devices"`
	Collection         map[string]CollectionState `json:"collection"`
}

func (s *Snapshot) JSON() (string, error) { data, err := json.Marshal(s); return string(data), err }
