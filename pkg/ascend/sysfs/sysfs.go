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
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type Port struct{ Name, State, PhysState, Rate, LinkLayer, Netdev, NodeGUID string }
type Reader struct{ Root string }

func NewReader(root string) *Reader {
	if root == "" {
		root = "/sys"
	}
	return &Reader{Root: root}
}
func (r *Reader) Ports() ([]Port, error) {
	matches, err := filepath.Glob(filepath.Join(r.Root, "class/infiniband/hrn5_*"))
	if err != nil {
		return nil, err
	}
	sort.Strings(matches)
	if len(matches) == 0 {
		return nil, fmt.Errorf("no hrn5 ports found")
	}
	out := make([]Port, 0, len(matches))
	for _, dir := range matches {
		read := func(rel string) string {
			data, _ := os.ReadFile(filepath.Join(dir, rel))
			return strings.TrimSpace(string(data))
		}
		out = append(out, Port{Name: filepath.Base(dir), State: read("ports/1/state"), PhysState: read("ports/1/phys_state"), Rate: read("ports/1/rate"), LinkLayer: read("ports/1/link_layer"), Netdev: read("ports/1/gid_attrs/ndevs/0"), NodeGUID: read("node_guid")})
	}
	return out, nil
}

// DavinciCount returns how many davinci* device entries exist under
// <root>/class/devdrv-class. An error means the directory could not be read
// (path missing, /sys not mounted, non-Ascend host), which is distinct from a
// readable directory that simply contains zero devices.
func (r *Reader) DavinciCount() (int, error) {
	dir := filepath.Join(r.Root, "class/devdrv-class")
	if fi, err := os.Stat(dir); err != nil {
		return 0, err
	} else if !fi.IsDir() {
		return 0, fmt.Errorf("%s is not a directory", dir)
	}
	matches, err := filepath.Glob(filepath.Join(dir, "davinci*"))
	if err != nil {
		return 0, err
	}
	return len(matches), nil
}
func (r *Reader) NetdevState(name string) (string, error) {
	data, err := os.ReadFile(filepath.Join(r.Root, "class/net", name, "operstate"))
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}
