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

/*
#cgo LDFLAGS: -ldl
#include <dlfcn.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "include/dcmi_v2_abi.h"

static void *sichek_dcmi_handle;
static int (*fn_init)(void);
static int (*fn_device_list)(int *, int *, int);
static int (*fn_health)(int, unsigned int *);
static int (*fn_error_codes)(int, int *, unsigned int *, unsigned int);
static int (*fn_error_info)(int, unsigned int, unsigned char *, int);
static int (*fn_temperature)(int, int *);
static int (*fn_power)(int, int *);
static int (*fn_voltage)(int, unsigned int *);
static int (*fn_hbm)(int, struct dcmi_hbm_info *);
static int (*fn_ecc)(int, enum dcmi_device_type, struct dcmi_ecc_info *);
static int (*fn_multi_util)(int, struct dcmi_multi_utilization_info *);
static int (*fn_boot)(int, enum dcmi_boot_status *);
static int (*fn_board)(int, struct dcmi_board_info *);
static int (*fn_chip)(int, struct dcmi_chip_info_v2 *);
static int (*fn_elabel)(int, struct dcmi_elabel_info *);
static int (*fn_mainboard)(int, unsigned int *);
static int (*fn_die)(int, enum dcmi_die_type, struct dcmi_die_id *);
static int (*fn_component_version)(int, enum dcmi_component_type, unsigned char *, unsigned int);
static int (*fn_port_count)(int, int *);
static int (*fn_port_list)(int, int, struct dcmi_port_info *);
static int (*fn_port_stats)(int, struct dcmi_ub_port_info *, struct dcmi_port_pkt_stats_info *);
static int (*fn_driver_health)(unsigned int *);
static int (*fn_dcmi_version)(char *, unsigned int);
static int (*fn_driver_version)(char *, unsigned int);

#define LOAD(name, type, symbol) name = (type)dlsym(sichek_dcmi_handle, symbol)
#define REQUIRED(fn) ((fn) == NULL ? -8255 : 0)

static int sichek_dcmi_open(const char *path) {
    sichek_dcmi_handle = dlopen(path, RTLD_LAZY | RTLD_GLOBAL);
    if (sichek_dcmi_handle == NULL) return -1;
    LOAD(fn_init, int (*)(void), "dcmiv2_init");
    LOAD(fn_device_list, int (*)(int *, int *, int), "dcmiv2_get_device_list");
    LOAD(fn_health, int (*)(int, unsigned int *), "dcmiv2_get_device_health");
    LOAD(fn_error_codes, int (*)(int, int *, unsigned int *, unsigned int), "dcmiv2_get_device_error_code_list");
    LOAD(fn_error_info, int (*)(int, unsigned int, unsigned char *, int), "dcmiv2_get_device_error_info");
    LOAD(fn_temperature, int (*)(int, int *), "dcmiv2_get_device_temperature");
    LOAD(fn_power, int (*)(int, int *), "dcmiv2_get_device_power_info");
    LOAD(fn_voltage, int (*)(int, unsigned int *), "dcmiv2_get_device_voltage");
    LOAD(fn_hbm, int (*)(int, struct dcmi_hbm_info *), "dcmiv2_get_device_hbm_info");
    LOAD(fn_ecc, int (*)(int, enum dcmi_device_type, struct dcmi_ecc_info *), "dcmiv2_get_device_ecc_info");
    LOAD(fn_multi_util, int (*)(int, struct dcmi_multi_utilization_info *), "dcmiv2_get_device_multi_utilization_rate");
    LOAD(fn_boot, int (*)(int, enum dcmi_boot_status *), "dcmiv2_get_device_boot_status");
    LOAD(fn_board, int (*)(int, struct dcmi_board_info *), "dcmiv2_get_device_board_info");
    LOAD(fn_chip, int (*)(int, struct dcmi_chip_info_v2 *), "dcmiv2_get_device_chip_info");
    LOAD(fn_elabel, int (*)(int, struct dcmi_elabel_info *), "dcmiv2_get_device_elabel_info");
    LOAD(fn_mainboard, int (*)(int, unsigned int *), "dcmiv2_get_mainboard_id");
    LOAD(fn_die, int (*)(int, enum dcmi_die_type, struct dcmi_die_id *), "dcmiv2_get_device_die_id");
    LOAD(fn_component_version, int (*)(int, enum dcmi_component_type, unsigned char *, unsigned int), "dcmiv2_get_device_component_static_version");
    LOAD(fn_port_count, int (*)(int, int *), "dcmiv2_get_device_port_count");
    LOAD(fn_port_list, int (*)(int, int, struct dcmi_port_info *), "dcmiv2_get_device_port_list_info");
    LOAD(fn_port_stats, int (*)(int, struct dcmi_ub_port_info *, struct dcmi_port_pkt_stats_info *), "dcmiv2_get_port_pkt_stats_info");
    LOAD(fn_driver_health, int (*)(unsigned int *), "dcmiv2_get_driver_health");
    LOAD(fn_dcmi_version, int (*)(char *, unsigned int), "dcmiv2_get_dcmi_version");
    LOAD(fn_driver_version, int (*)(char *, unsigned int), "dcmiv2_get_driver_version");
    return 0;
}
static void sichek_dcmi_close(void) {
    if (sichek_dcmi_handle) dlclose(sichek_dcmi_handle);
    sichek_dcmi_handle = NULL;
    fn_init = NULL;
    fn_device_list = NULL;
    fn_health = NULL;
    fn_error_codes = NULL;
    fn_error_info = NULL;
    fn_temperature = NULL;
    fn_power = NULL;
    fn_voltage = NULL;
    fn_hbm = NULL;
    fn_ecc = NULL;
    fn_multi_util = NULL;
    fn_boot = NULL;
    fn_board = NULL;
    fn_chip = NULL;
    fn_elabel = NULL;
    fn_mainboard = NULL;
    fn_die = NULL;
    fn_component_version = NULL;
    fn_port_count = NULL;
    fn_port_list = NULL;
    fn_port_stats = NULL;
    fn_driver_health = NULL;
    fn_dcmi_version = NULL;
    fn_driver_version = NULL;
}
static int sichek_dcmi_init(void) { return REQUIRED(fn_init) ? -8255 : fn_init(); }
static int sichek_dcmi_device_list(int *ids, int *count, int max) { return REQUIRED(fn_device_list) ? -8255 : fn_device_list(ids, count, max); }
static int sichek_dcmi_health(int id, unsigned int *v) { return REQUIRED(fn_health) ? -8255 : fn_health(id, v); }
static int sichek_dcmi_error_codes(int id, int *n, unsigned int *codes, unsigned int max) { return REQUIRED(fn_error_codes) ? -8255 : fn_error_codes(id, n, codes, max); }
static int sichek_dcmi_error_info(int id, unsigned int code, unsigned char *buf, int size) { return REQUIRED(fn_error_info) ? -8255 : fn_error_info(id, code, buf, size); }
static int sichek_dcmi_temperature(int id, int *v) { return REQUIRED(fn_temperature) ? -8255 : fn_temperature(id, v); }
static int sichek_dcmi_power(int id, int *v) { return REQUIRED(fn_power) ? -8255 : fn_power(id, v); }
static int sichek_dcmi_voltage(int id, unsigned int *v) { return REQUIRED(fn_voltage) ? -8255 : fn_voltage(id, v); }
static int sichek_dcmi_hbm(int id, struct dcmi_hbm_info *v) { return REQUIRED(fn_hbm) ? -8255 : fn_hbm(id, v); }
static int sichek_dcmi_ecc(int id, int typ, struct dcmi_ecc_info *v) { return REQUIRED(fn_ecc) ? -8255 : fn_ecc(id, (enum dcmi_device_type)typ, v); }
static int sichek_dcmi_multi_util(int id, struct dcmi_multi_utilization_info *v) { return REQUIRED(fn_multi_util) ? -8255 : fn_multi_util(id, v); }
static int sichek_dcmi_boot(int id, int *v) { return REQUIRED(fn_boot) ? -8255 : fn_boot(id, (enum dcmi_boot_status *)v); }
static int sichek_dcmi_board(int id, struct dcmi_board_info *v) { return REQUIRED(fn_board) ? -8255 : fn_board(id, v); }
static int sichek_dcmi_chip(int id, struct dcmi_chip_info_v2 *v) { return REQUIRED(fn_chip) ? -8255 : fn_chip(id, v); }
static int sichek_dcmi_elabel(int id, struct dcmi_elabel_info *v) { return REQUIRED(fn_elabel) ? -8255 : fn_elabel(id, v); }
static int sichek_dcmi_mainboard(int id, unsigned int *v) { return REQUIRED(fn_mainboard) ? -8255 : fn_mainboard(id, v); }
static int sichek_dcmi_die(int id, int typ, struct dcmi_die_id *v) { return REQUIRED(fn_die) ? -8255 : fn_die(id, (enum dcmi_die_type)typ, v); }
static int sichek_dcmi_component_version(int id, int typ, unsigned char *v, unsigned int n) { return REQUIRED(fn_component_version) ? -8255 : fn_component_version(id, (enum dcmi_component_type)typ, v, n); }
static int sichek_dcmi_port_count(int id, int *v) { return REQUIRED(fn_port_count) ? -8255 : fn_port_count(id, v); }
static int sichek_dcmi_port_list(int id, int n, struct dcmi_port_info *v) { return REQUIRED(fn_port_list) ? -8255 : fn_port_list(id, n, v); }
static int sichek_dcmi_port_stats(int id, uint32_t udie, uint32_t port, struct dcmi_port_pkt_stats_info *v) { struct dcmi_ub_port_info p = {udie, port}; return REQUIRED(fn_port_stats) ? -8255 : fn_port_stats(id, &p, v); }
static int sichek_dcmi_driver_health(unsigned int *v) { return REQUIRED(fn_driver_health) ? -8255 : fn_driver_health(v); }
static int sichek_dcmi_version(char *v, unsigned int n) { return REQUIRED(fn_dcmi_version) ? -8255 : fn_dcmi_version(v, n); }
static int sichek_dcmi_driver_version(char *v, unsigned int n) { return REQUIRED(fn_driver_version) ? -8255 : fn_driver_version(v, n); }
static int sichek_fill_port_stats_counters(const struct dcmi_port_pkt_stats_info *v, unsigned long long *out, int n) {
    int i = 0;
#define SICHEK_PORT_STAT_EMIT(idx, name) do { if (i >= n) return -1; out[i] = v->name; i++; } while (0);
    SICHEK_PORT_STAT_COUNTERS(SICHEK_PORT_STAT_EMIT)
#undef SICHEK_PORT_STAT_EMIT
    return i;
}
static int sichek_port_stat_counter_count(void) { return SICHEK_PORT_STAT_COUNTER_COUNT; }
static const char *sichek_port_stat_counter_name(int idx) {
    switch (idx) {
#define SICHEK_PORT_STAT_NAME_CASE(i, name) case i: return #name;
    SICHEK_PORT_STAT_COUNTERS(SICHEK_PORT_STAT_NAME_CASE)
#undef SICHEK_PORT_STAT_NAME_CASE
    default: return NULL;
    }
}
static size_t sichek_sizeof_ecc(void) { return sizeof(struct dcmi_ecc_info); }
static size_t sichek_sizeof_hbm(void) { return sizeof(struct dcmi_hbm_info); }
static size_t sichek_sizeof_port_stats(void) { return sizeof(struct dcmi_port_pkt_stats_info); }
*/
import "C"

import (
	"fmt"
	"unsafe"
)

type abiSizes struct{ ECC, HBM, PortStats uintptr }

func portStatCounterCount() int { return int(C.sichek_port_stat_counter_count()) }

func cPortStatCounterName(i int) (string, bool) {
	name := C.sichek_port_stat_counter_name(C.int(i))
	if name == nil {
		return "", false
	}
	return C.GoString(name), true
}

// portStatCounterNames is built from the header's X-macro list; it is the only
// Go-side list of counter names.
var portStatCounterNames = buildPortStatCounterNames()

func buildPortStatCounterNames() []string {
	n := portStatCounterCount()
	names := make([]string, n)
	for i := range names {
		name, ok := cPortStatCounterName(i)
		if !ok {
			panic(fmt.Sprintf("dcmi: port stat counter %d has no ABI name", i))
		}
		names[i] = name
	}
	return names
}

func currentABISizes() abiSizes {
	return abiSizes{uintptr(C.sichek_sizeof_ecc()), uintptr(C.sichek_sizeof_hbm()), uintptr(C.sichek_sizeof_port_stats())}
}
func (d *Dynamic) open(path string) error {
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))
	if C.sichek_dcmi_open(cPath) != 0 {
		return fmt.Errorf("dlopen %s failed", path)
	}
	return nil
}
func (d *Dynamic) close() { C.sichek_dcmi_close() }
func cStringBuffer(n int) (*C.char, []byte) {
	b := make([]byte, n)
	return (*C.char)(unsafe.Pointer(&b[0])), b
}

func cInit() int { return int(C.sichek_dcmi_init()) }
func decodeDeviceList(raw []int32, n, rc, max int) ([]int, error) {
	if rc != 0 {
		return nil, &Error{Op: "device_list", Code: rc}
	}
	if n < 0 || n > max || n > len(raw) {
		return nil, fmt.Errorf("device_list returned invalid count %d (max %d)", n, max)
	}
	out := make([]int, n)
	for i := range out {
		out[i] = int(raw[i])
	}
	return out, nil
}
func cDeviceList(max int) ([]int, error) {
	if max <= 0 {
		return nil, fmt.Errorf("device_list max count must be positive, got %d", max)
	}
	ids := make([]C.int, max)
	n := C.int(0)
	rc := C.sichek_dcmi_device_list(&ids[0], &n, C.int(max))
	raw := unsafe.Slice((*int32)(unsafe.Pointer(&ids[0])), max)
	return decodeDeviceList(raw, int(n), int(rc), max)
}
func cHealth(id int) (uint32, int) {
	v := C.uint(0)
	rc := C.sichek_dcmi_health(C.int(id), &v)
	return uint32(v), int(rc)
}
func cErrorCodes(id int, max int) ([]uint64, int, int) {
	codes := make([]C.uint, max)
	n := C.int(0)
	rc := C.sichek_dcmi_error_codes(C.int(id), &n, &codes[0], C.uint(max))
	out := make([]uint64, 0)
	if n >= 0 && int(n) <= len(codes) {
		out = make([]uint64, int(n))
		for i := range out {
			out[i] = uint64(codes[i])
		}
	}
	return out, int(n), int(rc)
}
func cErrorInfo(id int, code uint64) (string, int) {
	buf := make([]byte, 256)
	rc := C.sichek_dcmi_error_info(C.int(id), C.uint(code), (*C.uchar)(unsafe.Pointer(&buf[0])), C.int(len(buf)))
	return string(buf), int(rc)
}
func cTemperature(id int) (int, int) {
	v := C.int(0)
	rc := C.sichek_dcmi_temperature(C.int(id), &v)
	return int(v), int(rc)
}
func cPower(id int) (int, int) {
	v := C.int(0)
	rc := C.sichek_dcmi_power(C.int(id), &v)
	return int(v), int(rc)
}
func cVoltage(id int) (uint32, int) {
	v := C.uint(0)
	rc := C.sichek_dcmi_voltage(C.int(id), &v)
	return uint32(v), int(rc)
}
func cHBM(id int) (HBMInfo, int) {
	v := C.struct_dcmi_hbm_info{}
	rc := C.sichek_dcmi_hbm(C.int(id), &v)
	return HBMInfo{uint64(v.memory_size), uint32(v.freq), uint64(v.memory_usage), int(v.temp), uint32(v.bandwith_util_rate)}, int(rc)
}
func cECC(id int) (ECCInfo, int) {
	v := C.struct_dcmi_ecc_info{}
	rc := C.sichek_dcmi_ecc(C.int(id), C.int(2), &v)
	return ECCInfo{v.enable_flag != 0, uint32(v.single_bit_error_cnt), uint32(v.double_bit_error_cnt), uint32(v.total_single_bit_error_cnt), uint32(v.total_double_bit_error_cnt), uint32(v.single_bit_isolated_pages_cnt), uint32(v.double_bit_isolated_pages_cnt)}, int(rc)
}
func cMultiUtil(id int) (UtilizationInfo, int) {
	v := C.struct_dcmi_multi_utilization_info{}
	rc := C.sichek_dcmi_multi_util(C.int(id), &v)
	return UtilizationInfo{AIC: uint32(v.aic_util), AIV: uint32(v.aiv_util), AICore: uint32(v.aicore_util), NPU: uint32(v.npu_util)}, int(rc)
}
func cBoot(id int) (uint32, int) {
	v := C.int(0)
	rc := C.sichek_dcmi_boot(C.int(id), &v)
	return uint32(v), int(rc)
}
func cPortList(id int) ([]PortInfo, error) {
	n := C.int(0)
	if rc := C.sichek_dcmi_port_count(C.int(id), &n); rc != 0 {
		return nil, &Error{Op: "port_list", Code: int(rc)}
	}
	if n < 0 || n > 128 {
		return nil, fmt.Errorf("port_list returned invalid port count %d (max 128)", int(n))
	}
	ports := make([]C.struct_dcmi_port_info, int(n))
	if n > 0 {
		if rc := C.sichek_dcmi_port_list(C.int(id), n, &ports[0]); rc != 0 {
			return nil, &Error{Op: "port_list", Code: int(rc)}
		}
	}
	out := make([]PortInfo, 0, len(ports))
	for i := range ports {
		out = append(out, PortInfo{Mode: int(ports[i].port_mode), UDie: int(ports[i].udie_id), Port: int(ports[i].port_id)})
	}
	return out, nil
}
func cPortStats(id, udie, port int) (PortPktStats, error) {
	v := C.struct_dcmi_port_pkt_stats_info{}
	if rc := C.sichek_dcmi_port_stats(C.int(id), C.uint(udie), C.uint(port), &v); rc != 0 {
		return PortPktStats{}, &Error{Op: "port_pkt_stats", Code: int(rc)}
	}
	var vals [C.SICHEK_PORT_STAT_COUNTER_COUNT]C.ulonglong
	n := int(C.sichek_fill_port_stats_counters(&v, &vals[0], C.int(len(vals))))
	if n != len(portStatCounterNames) {
		return PortPktStats{}, fmt.Errorf("port_pkt_stats counter decode mismatch: filled %d, want %d", n, len(portStatCounterNames))
	}
	counters := make(map[string]uint64, len(portStatCounterNames))
	for i, name := range portStatCounterNames {
		counters[name] = uint64(vals[i])
	}
	return PortPktStats{
		Mode:               int(v.port_mode),
		CRCErrorSum:        counters["crc_error_sum"],
		CoreMIBRxPFCPkts:   counters["core_mib_rxpfcpkts"],
		RXDMAICRCErrQueue0: counters["rxdma_icrc_err_cnt_queue_0"],
		Counters:           counters,
	}, nil
}
func cDriverHealth() (uint32, int) {
	v := C.uint(0)
	rc := C.sichek_dcmi_driver_health(&v)
	return uint32(v), int(rc)
}
func cComponentVersion(id, typ int) (string, int) {
	buf := make([]byte, 64)
	rc := C.sichek_dcmi_component_version(C.int(id), C.int(typ), (*C.uchar)(unsafe.Pointer(&buf[0])), C.uint(len(buf)))
	return string(buf), int(rc)
}
func cVersions() (Versions, int, int) {
	dcmi := make([]byte, 64)
	driver := make([]byte, 64)
	rc1 := C.sichek_dcmi_version((*C.char)(unsafe.Pointer(&dcmi[0])), C.uint(len(dcmi)))
	if rc1 != 0 {
		return Versions{}, int(rc1), 0
	}
	rc2 := C.sichek_dcmi_driver_version((*C.char)(unsafe.Pointer(&driver[0])), C.uint(len(driver)))
	return Versions{string(dcmi), string(driver)}, int(rc1), int(rc2)
}
