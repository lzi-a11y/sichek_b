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
	"io"
	"os"
	"sigs.k8s.io/yaml"
	"strings"
)

//go:embed default_spec.yaml
var defaultSpecFS embed.FS

type Specs struct {
	Ubnet map[string]*UbnetSpec `json:"ubnet" yaml:"ubnet"`
}
type UbnetSpec struct {
	HRN5Count            int    `json:"hrn5_count" yaml:"hrn5_count"`
	PortsPerDevice       int    `json:"ports_per_device" yaml:"ports_per_device"`
	MinSpeedGbps         int    `json:"min_speed_gbps" yaml:"min_speed_gbps"`
	NICDriver            string `json:"nic_driver" yaml:"nic_driver"`
	CheckPFC             bool   `json:"check_pfc" yaml:"check_pfc"`
	UBErrorCriticalDelta uint64 `json:"ub_error_critical_delta" yaml:"ub_error_critical_delta"`
}

func LoadSpecs(r io.Reader, chipName string) (*UbnetSpec, error) {
	var all Specs
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	if err = yaml.Unmarshal(data, &all); err != nil {
		return nil, err
	}
	if all.Ubnet == nil {
		all.Ubnet = map[string]*UbnetSpec{}
	}
	if s := all.Ubnet[chipName]; s != nil {
		return s, nil
	}
	if s := all.Ubnet["default"]; s != nil {
		return s, nil
	}
	return DefaultSpec(), nil
}
func LookupSpec(path, chipName string) (*UbnetSpec, error) {
	if path == "" {
		return DefaultSpec(), nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return LoadSpecs(strings.NewReader(string(data)), chipName)
}
func DefaultSpec() *UbnetSpec {
	data, err := defaultSpecFS.ReadFile("default_spec.yaml")
	if err != nil {
		panic(err)
	}
	s, err := LoadSpecs(strings.NewReader(string(data)), "Ascend950DT")
	if err != nil {
		panic(err)
	}
	return s
}
