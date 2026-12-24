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
package sysfs

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReaderCollectsHRN5AndNetdev(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "class/infiniband/hrn5_0/ports/1")
	require.NoError(t, os.MkdirAll(filepath.Join(base, "gid_attrs/ndevs"), 0o755))
	for name, value := range map[string]string{"state": "4: ACTIVE\n", "phys_state": "5: LinkUp\n", "rate": "400 Gb/sec (8X HDR)\n", "link_layer": "Ethernet\n"} {
		require.NoError(t, os.WriteFile(filepath.Join(base, name), []byte(value), 0o644))
	}
	require.NoError(t, os.WriteFile(filepath.Join(base, "gid_attrs/ndevs/0"), []byte("ens0f0\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(filepath.Dir(filepath.Dir(base)), "node_guid"), []byte("0x1\n"), 0o644))
	got, err := NewReader(root).Ports()
	require.NoError(t, err)
	require.Equal(t, []Port{{Name: "hrn5_0", State: "4: ACTIVE", PhysState: "5: LinkUp", Rate: "400 Gb/sec (8X HDR)", LinkLayer: "Ethernet", Netdev: "ens0f0", NodeGUID: "0x1"}}, got)
}

func TestReaderDavinciCount(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "class/devdrv-class/davinci0"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "class/devdrv-class/davinci1"), 0o755))
	count, err := NewReader(root).DavinciCount()
	require.NoError(t, err)
	require.Equal(t, 2, count)
}

func TestReaderDavinciCountDistinguishesEmptyFromUnreadable(t *testing.T) {
	t.Run("missing directory is an error", func(t *testing.T) {
		count, err := NewReader(t.TempDir()).DavinciCount()
		require.Error(t, err)
		require.Equal(t, 0, count)
	})
	t.Run("existing directory without devices is zero", func(t *testing.T) {
		root := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(root, "class/devdrv-class"), 0o755))
		count, err := NewReader(root).DavinciCount()
		require.NoError(t, err)
		require.Equal(t, 0, count)
	})
}
