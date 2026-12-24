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
package dcmi

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

//go:embed include/dcmi_v2_abi.h
var dcmiHeaderSource []byte

// stubDCMISource implements just enough of the dcmiv2_* surface for the cgo
// loader to exercise the real binding. Counter fields are stamped with values
// derived from their index in the ABI X-macro list so the Go test can verify
// that every name maps to the exact struct field it names.
const stubDCMISource = `
#include <string.h>
#include "dcmi_v2_abi.h"

int dcmiv2_init(void) { return 0; }

int dcmiv2_get_device_list(int *ids, int *count, int max) {
    if (max < 2) { *count = 0; return 0; }
    ids[0] = 3;
    ids[1] = 5;
    *count = 2;
    return 0;
}

int dcmiv2_get_device_port_count(int dev, int *port_count) {
    (void)dev;
    *port_count = 2;
    return 0;
}

int dcmiv2_get_device_port_list_info(int dev, int port_count, struct dcmi_port_info *list) {
    (void)dev;
    if (port_count >= 1) { list[0].udie_id = 1; list[0].port_id = 7; list[0].port_mode = 1; }
    if (port_count >= 2) { list[1].udie_id = 2; list[1].port_id = 9; list[1].port_mode = 0; }
    return 0;
}

int dcmiv2_get_device_multi_utilization_rate(int dev, struct dcmi_multi_utilization_info *u) {
    u->aic_util = (unsigned int)(dev + 1);
    u->aiv_util = (unsigned int)(dev + 2);
    u->aicore_util = (unsigned int)(dev + 3);
    u->npu_util = (unsigned int)(dev + 4);
    return 0;
}

int dcmiv2_get_dcmi_version(char *buf, unsigned int n) {
    /* Like the vendor library, write a short NUL-terminated string and leave
     * the rest of the caller's buffer untouched (the Go side zeros it). */
    if (n < 12) { return -1; }
    strcpy(buf, "25.0.rc1.5");
    return 0;
}

int dcmiv2_get_driver_version(char *buf, unsigned int n) {
    if (n < 12) { return -1; }
    strcpy(buf, "25.1.rc3.2");
    return 0;
}

int dcmiv2_get_device_component_static_version(int dev, int typ, unsigned char *buf, unsigned int n) {
    (void)dev;
    (void)typ;
    if (n < 12) { return -1; }
    strcpy((char *)buf, "9.2.0.105.200");
    return 0;
}

int dcmiv2_get_port_pkt_stats_info(int dev, struct dcmi_ub_port_info *p, struct dcmi_port_pkt_stats_info *s) {
    (void)dev;
    (void)p;
    memset(s, 0, sizeof(*s));
    s->port_mode = 2;
#define SICHEK_STUB_STAMP(idx, name) s->name = (unsigned long long)(1000 + idx);
    SICHEK_PORT_STAT_COUNTERS(SICHEK_STUB_STAMP)
#undef SICHEK_STUB_STAMP
    s->reserved[0] = 0xDEADBEEFULL;
    return 0;
}
`

// stubCompiler locates the C compiler used to build the stub shared library.
// It honours $CC (the same way cgo does), then falls back to gcc and cc.
func stubCompiler() (string, []string, error) {
	looked := make([]string, 0, 3)
	if cc := strings.TrimSpace(os.Getenv("CC")); cc != "" {
		fields := strings.Fields(cc)
		looked = append(looked, fields[0])
		if p, err := exec.LookPath(fields[0]); err == nil {
			return p, fields[1:], nil
		}
	}
	for _, name := range []string{"gcc", "cc"} {
		looked = append(looked, name)
		if p, err := exec.LookPath(name); err == nil {
			return p, nil, nil
		}
	}
	return "", nil, fmt.Errorf("no C compiler found (looked for %s)", strings.Join(looked, ", "))
}

func buildStubDCMILibrary(t *testing.T) string {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("stub shared library test is linux-only")
	}
	compiler, extraFlags, err := stubCompiler()
	if err != nil {
		t.Skip(err.Error() + ": cannot build stub libdcmi.so")
	}
	dir := t.TempDir()
	includeDir := filepath.Join(dir, "include")
	require.NoError(t, os.MkdirAll(includeDir, 0o700))
	// The header is embedded so the test also works under `go test -trimpath`,
	// where runtime.Caller paths are not real filesystem paths.
	require.NoError(t, os.WriteFile(filepath.Join(includeDir, "dcmi_v2_abi.h"), dcmiHeaderSource, 0o600))
	src := filepath.Join(dir, "stub_dcmi.c")
	so := filepath.Join(dir, "libdcmi_stub.so")
	require.NoError(t, os.WriteFile(src, []byte(stubDCMISource), 0o600))
	args := append([]string{}, extraFlags...)
	args = append(args, "-shared", "-fPIC", "-Wall", "-Wextra", "-I", includeDir, "-o", so, src)
	cmd := exec.Command(compiler, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("build stub shared library: %v\n%s", err, out)
	}
	return so
}

func TestCgoBindingAgainstStubLibrary(t *testing.T) {
	so := buildStubDCMILibrary(t)
	d, err := Open(so)
	require.NoError(t, err)
	// Close zeroes the package-level dlopen handle and clears every loaded
	// function pointer, so later tests (and post-Close calls) see the
	// unsupported error instead of a stale pointer into the unloaded library.
	defer d.Close()

	ids, err := d.DeviceList()
	require.NoError(t, err)
	require.Equal(t, []int{3, 5}, ids)

	ports, err := d.PortList(3)
	require.NoError(t, err)
	require.Equal(t, []PortInfo{{Mode: 1, UDie: 1, Port: 7}, {Mode: 0, UDie: 2, Port: 9}}, ports)

	util, err := d.MultiUtil(3)
	require.NoError(t, err)
	require.Equal(t, UtilizationInfo{AIC: 4, AIV: 5, AICore: 6, NPU: 7}, util)

	stats, err := d.PortPktStats(3, 1, 7)
	require.NoError(t, err)
	require.Equal(t, 2, stats.Mode)
	require.Len(t, stats.Counters, 52)
	for i, name := range portStatCounterNames {
		require.Equal(t, uint64(1000+i), stats.Counters[name], "counter %s", name)
	}
	require.NotContains(t, stats.Counters, "port_mode")
	require.NotContains(t, stats.Counters, "reserved")
	require.Equal(t, uint64(1039), stats.CRCErrorSum)
	require.Equal(t, uint64(1042), stats.CoreMIBRxPFCPkts)
	require.Equal(t, uint64(1048), stats.RXDMAICRCErrQueue0)

	// Version strings come back from a fixed-size C buffer; the binding must
	// strip the trailing NULs or every version comparison fails downstream.
	versions, err := d.Versions()
	require.NoError(t, err)
	require.Equal(t, "25.0.rc1.5", versions.DCMI)
	require.Equal(t, "25.1.rc3.2", versions.Driver)
	require.NotContains(t, versions.DCMI, "\x00")
	require.NotContains(t, versions.Driver, "\x00")

	component, err := d.ComponentVersion(3, ComponentTypeIMU)
	require.NoError(t, err)
	require.Equal(t, "9.2.0.105.200", component)
	require.NotContains(t, component, "\x00")
}

func TestClosedHandleReturnsUnsupportedInsteadOfCrashing(t *testing.T) {
	so := buildStubDCMILibrary(t)
	d, err := Open(so)
	require.NoError(t, err)
	d.Close()
	d.Close() // idempotent: a second Close must be a no-op

	ids, err := d.DeviceList()
	require.Error(t, err)
	require.Nil(t, ids)
	require.True(t, errors.Is(err, ErrUnsupported), "got %v", err)

	_, err = d.PortList(3)
	require.Error(t, err)
	require.True(t, errors.Is(err, ErrUnsupported), "got %v", err)

	_, err = d.PortPktStats(3, 1, 7)
	require.Error(t, err)
	require.True(t, errors.Is(err, ErrUnsupported), "got %v", err)

	_, err = d.MultiUtil(3)
	require.Error(t, err)
	require.True(t, errors.Is(err, ErrUnsupported), "got %v", err)
}

// Two components share the process-global DCMI handle: one Open per component,
// one Close per component. Closing one handle must not unload the library the
// other is still using, and the handle must be reopened cleanly after the last
// Close.
func TestTwoHandlesShareTheLibraryUntilTheLastClose(t *testing.T) {
	so := buildStubDCMILibrary(t)
	a, err := Open(so)
	require.NoError(t, err)
	b, err := Open(so)
	require.NoError(t, err)

	// Closing a must leave b fully usable.
	a.Close()
	require.NoError(t, b.Init())
	ids, err := b.DeviceList()
	require.NoError(t, err)
	require.Equal(t, []int{3, 5}, ids)

	// Close a second time: must not decrement the shared refcount again, so b
	// still works.
	a.Close()
	ids, err = b.DeviceList()
	require.NoError(t, err)
	require.Equal(t, []int{3, 5}, ids)

	// Last handle closed: calls on it are unsupported, not a crash.
	b.Close()
	ids, err = b.DeviceList()
	require.Error(t, err)
	require.Nil(t, ids)
	require.True(t, errors.Is(err, ErrUnsupported), "got %v", err)
	_, err = b.PortList(3)
	require.True(t, errors.Is(err, ErrUnsupported), "got %v", err)

	// A fresh Open after the last Close works again.
	c, err := Open(so)
	require.NoError(t, err)
	defer c.Close()
	require.NoError(t, c.Init())
	ids, err = c.DeviceList()
	require.NoError(t, err)
	require.Equal(t, []int{3, 5}, ids)
}

// Interleaved closes in any order leave the remaining handle usable, and a
// failed dlopen leaves the refcount untouched so a later Open still works.
func TestOpenFailureDoesNotHoldAReference(t *testing.T) {
	so := buildStubDCMILibrary(t)
	handle, err := Open(filepath.Join(t.TempDir(), "missing.so"))
	require.Error(t, err)
	require.Nil(t, handle)

	d, err := Open(so)
	require.NoError(t, err)
	defer d.Close()
	ids, err := d.DeviceList()
	require.NoError(t, err)
	require.Equal(t, []int{3, 5}, ids)
}
