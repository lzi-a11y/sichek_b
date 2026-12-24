package utils

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestIsAscendNPUExistChecksDavinciDeviceAndSysfs(t *testing.T) {
	root := t.TempDir()
	t.Setenv("SICHEK_ASCEND_DEV_ROOT", root)
	t.Setenv("SICHEK_ASCEND_SYSFS_ROOT", filepath.Join(root, "sys"))

	require.False(t, IsAscendNPUExist())
	require.NoError(t, os.MkdirAll(filepath.Join(root, "sys/class/devdrv-class/davinci0"), 0o755))
	require.True(t, IsAscendNPUExist())
}
