package config

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoadSpecsUsesChipNameThenDefault(t *testing.T) {
	data := []byte("ascend:\n  Ascend950DT:\n    device_count: 8\n  default:\n    device_count: 1\n")

	got, err := LoadSpecs(bytes.NewReader(data), "Ascend950DT")
	require.NoError(t, err)
	require.Equal(t, 8, got.DeviceCount)

	fallback, err := LoadSpecs(bytes.NewReader(data), "Unknown")
	require.NoError(t, err)
	require.Equal(t, 1, fallback.DeviceCount)
}

func TestDefaultSpecHasAscend950DTBaseline(t *testing.T) {
	got, err := LoadSpecs(bytes.NewReader([]byte("{}")), "Ascend950DT")
	require.NoError(t, err)
	require.Equal(t, 8, got.DeviceCount)
}
