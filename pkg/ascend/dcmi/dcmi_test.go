package dcmi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMockProvidesDeviceHealthData(t *testing.T) {
	m := &Mock{IDs: []int{0, 1}, HealthByID: map[int]uint32{0: 0, 1: 2}, ErrorsByID: map[int][]uint64{1: {0x40F84E00}}}
	ids, err := m.DeviceList()
	require.NoError(t, err)
	require.Equal(t, []int{0, 1}, ids)
	health, err := m.Health(1)
	require.NoError(t, err)
	require.Equal(t, uint32(2), health)
}

func TestOpenMissingLibrary(t *testing.T) {
	_, err := Open(filepath.Join(t.TempDir(), "missing.so"))
	require.Error(t, err)
}

func TestBindingContainsOnlyV2SymbolNames(t *testing.T) {
	for _, name := range []string{"dcmi.go", "dcmi_cgo.go", "include/dcmi_v2_abi.h"} {
		data, err := os.ReadFile(name)
		require.NoError(t, err)
		text := string(data)
		require.NotContains(t, text, `"dcmi_init"`)
		require.NotContains(t, text, `"dcmi_get_`)
		if name == "dcmi_cgo.go" {
			require.True(t, strings.Contains(text, "dcmiv2_"))
		}
	}
}
