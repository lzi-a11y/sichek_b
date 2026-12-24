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
