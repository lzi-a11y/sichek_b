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
