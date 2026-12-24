package dcmi

/*
#cgo LDFLAGS: -ldl
#include <dlfcn.h>
#include <stdint.h>
#include <stdio.h>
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
static void sichek_dcmi_close(void) { if (sichek_dcmi_handle) dlclose(sichek_dcmi_handle); sichek_dcmi_handle = NULL; }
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
#define SICHEK_PORT_STAT_COUNTERS 52
static int sichek_fill_port_stats_counters(const struct dcmi_port_pkt_stats_info *v, unsigned long long *out, int n) {
    if (n < SICHEK_PORT_STAT_COUNTERS) return -1;
    int i = 0;
    out[i++] = v->ub_glb_ipv4_pkt_cnt_rx;
    out[i++] = v->ub_glb_ipv6_pkt_cnt_rx;
    out[i++] = v->unic_ipv4_pkt_cnt_rx;
    out[i++] = v->unic_ipv6_pkt_cnt_rx;
    out[i++] = v->ub_clan_pkt_cnt_rx;
    out[i++] = v->ub_umoc_ctph_cnt_rx;
    out[i++] = v->ub_umoc_ntph_cnt_rx;
    out[i++] = v->ub_mem_pkt_cnt_rx;
    out[i++] = v->unknown_pkt_cnt_rx;
    out[i++] = v->drop_ind_cnt_rx;
    out[i++] = v->err_ind_cnt_rx;
    out[i++] = v->to_host_pkt_cnt_rx;
    out[i++] = v->to_imp_pkt_cnt_rx;
    out[i++] = v->to_mar_pkt_cnt_rx;
    out[i++] = v->to_link_pkt_cnt_rx;
    out[i++] = v->to_noc_pkt_cnt_rx;
    out[i++] = v->route_err_cnt_rx;
    out[i++] = v->out_err_cnt_rx;
    out[i++] = v->length_err_cnt_rx;
    out[i++] = v->rx_busi_flit_num;
    out[i++] = v->rx_send_ack_flit;
    out[i++] = v->ub_glb_ipv4_pkt_cnt_tx;
    out[i++] = v->ub_glb_ipv6_pkt_cnt_tx;
    out[i++] = v->unic_ipv4_pkt_cnt_tx;
    out[i++] = v->unic_ipv6_pkt_cnt_tx;
    out[i++] = v->ub_clan_pkt_cnt_tx;
    out[i++] = v->ub_umoc_ctph_cnt_tx;
    out[i++] = v->ub_umoc_ntph_cnt_tx;
    out[i++] = v->ub_mem_pkt_cnt_tx;
    out[i++] = v->unknown_pkt_cnt_tx;
    out[i++] = v->drop_ind_cnt_tx;
    out[i++] = v->err_ind_cnt_tx;
    out[i++] = v->lpbk_ind_cnt_tx;
    out[i++] = v->out_err_cnt_tx;
    out[i++] = v->length_err_cnt_tx;
    out[i++] = v->tx_busi_flit_num;
    out[i++] = v->tx_recv_ack_flit;
    out[i++] = v->retry_req_sum;
    out[i++] = v->retry_ack_sum;
    out[i++] = v->crc_error_sum;
    out[i++] = v->core_mib_rxpausepkts;
    out[i++] = v->core_mib_txpausepkts;
    out[i++] = v->core_mib_rxpfcpkts;
    out[i++] = v->core_mib_txpfcpkts;
    out[i++] = v->core_mib_rxbadpkts;
    out[i++] = v->core_mib_txbadpkts;
    out[i++] = v->core_mib_rxbadoctets;
    out[i++] = v->core_mib_txbadoctets;
    out[i++] = v->rxdma_icrc_err_cnt_queue_0;
    out[i++] = v->rxdma_icrc_err_cnt_queue_1;
    out[i++] = v->rxdma_icrc_err_cnt_queue_2;
    out[i++] = v->rxdma_icrc_err_cnt_queue_3;
    return i;
}
static size_t sichek_sizeof_ecc(void) { return sizeof(struct dcmi_ecc_info); }
static size_t sichek_sizeof_hbm(void) { return sizeof(struct dcmi_hbm_info); }
static size_t sichek_sizeof_port_stats(void) { return sizeof(struct dcmi_port_pkt_stats_info); }
*/
import "C"

import (
	"encoding/binary"
	"fmt"
	"unsafe"
)

type abiSizes struct{ ECC, HBM, PortStats uintptr }

// portStatCounterNames lists every dcmi_port_pkt_stats_info counter field in
// header order, between port_mode and reserved. It must mirror
// sichek_fill_port_stats_counters in the C block above.
var portStatCounterNames = []string{
	"ub_glb_ipv4_pkt_cnt_rx",
	"ub_glb_ipv6_pkt_cnt_rx",
	"unic_ipv4_pkt_cnt_rx",
	"unic_ipv6_pkt_cnt_rx",
	"ub_clan_pkt_cnt_rx",
	"ub_umoc_ctph_cnt_rx",
	"ub_umoc_ntph_cnt_rx",
	"ub_mem_pkt_cnt_rx",
	"unknown_pkt_cnt_rx",
	"drop_ind_cnt_rx",
	"err_ind_cnt_rx",
	"to_host_pkt_cnt_rx",
	"to_imp_pkt_cnt_rx",
	"to_mar_pkt_cnt_rx",
	"to_link_pkt_cnt_rx",
	"to_noc_pkt_cnt_rx",
	"route_err_cnt_rx",
	"out_err_cnt_rx",
	"length_err_cnt_rx",
	"rx_busi_flit_num",
	"rx_send_ack_flit",
	"ub_glb_ipv4_pkt_cnt_tx",
	"ub_glb_ipv6_pkt_cnt_tx",
	"unic_ipv4_pkt_cnt_tx",
	"unic_ipv6_pkt_cnt_tx",
	"ub_clan_pkt_cnt_tx",
	"ub_umoc_ctph_cnt_tx",
	"ub_umoc_ntph_cnt_tx",
	"ub_mem_pkt_cnt_tx",
	"unknown_pkt_cnt_tx",
	"drop_ind_cnt_tx",
	"err_ind_cnt_tx",
	"lpbk_ind_cnt_tx",
	"out_err_cnt_tx",
	"length_err_cnt_tx",
	"tx_busi_flit_num",
	"tx_recv_ack_flit",
	"retry_req_sum",
	"retry_ack_sum",
	"crc_error_sum",
	"core_mib_rxpausepkts",
	"core_mib_txpausepkts",
	"core_mib_rxpfcpkts",
	"core_mib_txpfcpkts",
	"core_mib_rxbadpkts",
	"core_mib_txbadpkts",
	"core_mib_rxbadoctets",
	"core_mib_txbadoctets",
	"rxdma_icrc_err_cnt_queue_0",
	"rxdma_icrc_err_cnt_queue_1",
	"rxdma_icrc_err_cnt_queue_2",
	"rxdma_icrc_err_cnt_queue_3",
}

func portStatCounterCount() int { return int(C.SICHEK_PORT_STAT_COUNTERS) }

// decodePortStats extracts counter fields from the first 520 bytes of a
// dcmi_port_pkt_stats_info image. The layout is little-endian on both amd64
// and aarch64 targets.
func decodePortStats(raw []byte) (PortPktStats, error) {
	const statsSize = 520
	if len(raw) < statsSize {
		return PortPktStats{}, fmt.Errorf("port stats buffer too small: %d < %d", len(raw), statsSize)
	}
	counters := make(map[string]uint64, len(portStatCounterNames))
	for i, name := range portStatCounterNames {
		off := 8 + i*8
		if off+8 > 424 {
			return PortPktStats{}, fmt.Errorf("counter %s offset %d overlaps reserved", name, off)
		}
		counters[name] = binary.LittleEndian.Uint64(raw[off : off+8])
	}
	return PortPktStats{
		Mode:               int(int32(binary.LittleEndian.Uint32(raw[0:4]))),
		CRCErrorSum:        counters["crc_error_sum"],
		CoreMIBRxPFCPkts:   counters["core_mib_rxpfcpkts"],
		RXDMAICRCErrQueue0: counters["rxdma_icrc_err_cnt_queue_0"],
		Counters:           counters,
	}, nil
}

func currentABISizes() abiSizes {
	return abiSizes{uintptr(C.sichek_sizeof_ecc()), uintptr(C.sichek_sizeof_hbm()), uintptr(C.sichek_sizeof_port_stats())}
}
func (d *Dynamic) open(path string) error {
	if C.sichek_dcmi_open(C.CString(path)) != 0 {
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
func decodeDeviceList(raw []int32, n, rc, max int) ([]int, int) {
	if rc != 0 {
		return nil, rc
	}
	if n < 0 || n > max || n > len(raw) {
		return nil, -8001
	}
	out := make([]int, n)
	for i := range out {
		out[i] = int(raw[i])
	}
	return out, rc
}
func cDeviceList(max int) ([]int, int, int) {
	ids := make([]C.int, max)
	n := C.int(0)
	rc := C.sichek_dcmi_device_list(&ids[0], &n, C.int(max))
	raw := make([]int32, len(ids))
	for i := range ids {
		raw[i] = int32(ids[i])
	}
	idsOut, rcOut := decodeDeviceList(raw, int(n), int(rc), max)
	return idsOut, int(n), rcOut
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
func cPortList(id int) ([]PortInfo, int, int) {
	n := C.int(0)
	rc := C.sichek_dcmi_port_count(C.int(id), &n)
	if rc != 0 {
		return nil, int(n), int(rc)
	}
	if n < 0 || n > 128 {
		return nil, int(n), -8001
	}
	ports := make([]C.struct_dcmi_port_info, int(n))
	if n > 0 {
		rc = C.sichek_dcmi_port_list(C.int(id), n, &ports[0])
	}
	out := make([]PortInfo, 0, len(ports))
	if rc == 0 {
		for i := range ports {
			out = append(out, PortInfo{Mode: int(ports[i].port_mode), UDie: int(ports[i].udie_id), Port: int(ports[i].port_id)})
		}
	}
	return out, int(n), int(rc)
}
func cPortStats(id, udie, port int) (PortPktStats, int) {
	v := C.struct_dcmi_port_pkt_stats_info{}
	rc := C.sichek_dcmi_port_stats(C.int(id), C.uint(udie), C.uint(port), &v)
	if rc != 0 {
		return PortPktStats{}, int(rc)
	}
	var vals [C.SICHEK_PORT_STAT_COUNTERS]C.ulonglong
	n := C.sichek_fill_port_stats_counters(&v, &vals[0], C.int(len(vals)))
	counters := make(map[string]uint64, len(portStatCounterNames))
	if int(n) == len(portStatCounterNames) {
		for i, name := range portStatCounterNames {
			counters[name] = uint64(vals[i])
		}
	} else {
		decoded, err := decodePortStats(unsafe.Slice((*byte)(unsafe.Pointer(&v)), int(unsafe.Sizeof(v))))
		if err != nil {
			return PortPktStats{}, -8001
		}
		counters = decoded.Counters
	}
	return PortPktStats{
		Mode:               int(v.port_mode),
		CRCErrorSum:        counters["crc_error_sum"],
		CoreMIBRxPFCPkts:   counters["core_mib_rxpfcpkts"],
		RXDMAICRCErrQueue0: counters["rxdma_icrc_err_cnt_queue_0"],
		Counters:           counters,
	}, int(rc)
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
