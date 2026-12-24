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
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoadSpecsUsesChipNameThenDefault(t *testing.T) {
	data := []byte("ubnet:\n  Ascend950DT:\n    hrn5_count: 8\n  default:\n    hrn5_count: 1\n")

	got, err := LoadSpecs(bytes.NewReader(data), "Ascend950DT")
	require.NoError(t, err)
	require.Equal(t, 8, got.HRN5Count)

	fallback, err := LoadSpecs(bytes.NewReader(data), "Unknown")
	require.NoError(t, err)
	require.Equal(t, 1, fallback.HRN5Count)
}

func TestDefaultSpecHasAscend950DTBaseline(t *testing.T) {
	got, err := LoadSpecs(bytes.NewReader([]byte("{}")), "Ascend950DT")
	require.NoError(t, err)
	require.Equal(t, 8, got.HRN5Count)
	require.Equal(t, 17, got.PortsPerDevice)
}
