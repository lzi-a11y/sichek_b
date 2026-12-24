package dcmi

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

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

func buildStubDCMILibrary(t *testing.T) string {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("stub shared library test is linux-only")
	}
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not available: cannot build stub libdcmi.so")
	}
	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok)
	pkgDir := filepath.Dir(file)
	dir := t.TempDir()
	src := filepath.Join(dir, "stub_dcmi.c")
	so := filepath.Join(dir, "libdcmi_stub.so")
	require.NoError(t, os.WriteFile(src, []byte(stubDCMISource), 0o600))
	cmd := exec.Command(gcc, "-shared", "-fPIC", "-Wall", "-Wextra", "-I", filepath.Join(pkgDir, "include"), "-o", so, src)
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
	defer d.Close() // clears the package-level dlopen handle so later tests are unaffected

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
}
