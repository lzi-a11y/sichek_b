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
package config

import (
	"embed"
	"fmt"
	"io"
	"os"
	"strings"

	"sigs.k8s.io/yaml"
)

//go:embed default_spec.yaml
var defaultSpecFS embed.FS

type Specs struct {
	Ascend map[string]*AscendSpec `json:"ascend" yaml:"ascend"`
}
type AscendSpec struct {
	DeviceCount        int               `json:"device_count" yaml:"device_count"`
	DriverVersion      string            `json:"driver_version" yaml:"driver_version"`
	FirmwareVersion    string            `json:"firmware_version" yaml:"firmware_version"`
	Temperature        TemperatureSpec   `json:"temperature" yaml:"temperature"`
	Power              PowerSpec         `json:"power" yaml:"power"`
	Voltage            VoltageSpec       `json:"voltage" yaml:"voltage"`
	HBMECC             HBMECCTestSpec    `json:"hbm_ecc" yaml:"hbm_ecc"`
	FaultCodeOverrides map[string]string `json:"fault_code_overrides" yaml:"fault_code_overrides"`
}
type TemperatureSpec struct {
	WarningC  *float64 `json:"warning_c" yaml:"warning_c"`
	CriticalC *float64 `json:"critical_c" yaml:"critical_c"`
}
type PowerSpec struct {
	MaxW *float64 `json:"max_w" yaml:"max_w"`
}
type VoltageSpec struct {
	MinV *float64 `json:"min_v" yaml:"min_v"`
	MaxV *float64 `json:"max_v" yaml:"max_v"`
}
type HBMECCTestSpec struct {
	SingleBitDeltaPerInterval uint64 `json:"single_bit_delta_per_interval" yaml:"single_bit_delta_per_interval"`
}

func LoadSpecs(r io.Reader, chipName string) (*AscendSpec, error) {
	var all Specs
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	if err = yaml.Unmarshal(data, &all); err != nil {
		return nil, err
	}
	if all.Ascend == nil {
		all.Ascend = map[string]*AscendSpec{}
	}
	if s := all.Ascend[chipName]; s != nil {
		return s, nil
	}
	if s := all.Ascend["default"]; s != nil {
		return s, nil
	}
	return DefaultSpec(), nil
}
func LookupSpec(path, chipName string) (*AscendSpec, error) {
	if path == "" {
		return DefaultSpec(), nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return LoadSpecs(strings.NewReader(string(data)), chipName)
}
func DefaultSpec() *AscendSpec {
	data, err := defaultSpecFS.ReadFile("default_spec.yaml")
	if err != nil {
		panic(err)
	}
	s, err := LoadSpecs(strings.NewReader(string(data)), "Ascend950DT")
	if err != nil {
		panic(fmt.Sprintf("default ascend spec: %v", err))
	}
	return s
}
