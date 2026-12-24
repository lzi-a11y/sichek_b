#ifndef SICHEK_DCMI_V2_ABI_H
#define SICHEK_DCMI_V2_ABI_H

/*
 * Provenance and licence.
 *
 * This file was written for sichek to declare only the DCMI v2 types and
 * prototypes that sichek calls, laid out to match the vendor header shipped
 * on the Ascend 950DT node (/usr/local/Ascend/driver/include/
 * dcmi_interface_api.h, CANN Open Software License Agreement 2.0,
 * Copyright (c) 2026 Huawei).
 *
 * No vendor comments or other vendor text were copied; the ABI field names
 * and types are facts about the driver interface.
 *
 * SPDX-License-Identifier: Apache-2.0
 */

#include <stddef.h>
#include <stdint.h>

enum dcmi_boot_status {
    DCMI_BOOT_STATUS_UNINIT = 0,
    DCMI_BOOT_STATUS_BIOS = 1,
    DCMI_BOOT_STATUS_OS = 2,
    DCMI_BOOT_STATUS_FINISH = 3,
    DCMI_SYSTEM_START_FINISH = 16,
};

enum dcmi_device_type { DCMI_DEVICE_TYPE_DDR = 0, DCMI_DEVICE_TYPE_SRAM = 1, DCMI_DEVICE_TYPE_HBM = 2, DCMI_DEVICE_TYPE_NPU = 3 };
/* Vendor enumerator names below are kept verbatim from the node DCMI header;
 * this header is only ever compiled on its own, so they cannot collide. */
enum dcmi_die_type { NDIE = 0, VDIE = 1, DDIE = 2, INVALID_DIE = 3 };
enum dcmi_component_type { DCMI_COMPONENT_IMU = 8 };
enum dcmi_event_type { DCMI_DMS_FAULT_EVENT = 0, DCMI_EVENT_TYPE_MAX = 1 };

struct dcmi_ecc_info {
    int enable_flag;
    uint32_t single_bit_error_cnt;
    uint32_t double_bit_error_cnt;
    uint32_t total_single_bit_error_cnt;
    uint32_t total_double_bit_error_cnt;
    uint32_t single_bit_isolated_pages_cnt;
    uint32_t double_bit_isolated_pages_cnt;
};
struct dcmi_hbm_info {
    uint64_t memory_size;
    uint32_t freq;
    uint64_t memory_usage;
    int temp;
    uint32_t bandwith_util_rate;
};
struct dcmi_ub_port_info { uint32_t udie_id; uint32_t port_id; };
struct dcmi_port_info { int32_t udie_id; int32_t port_id; int32_t port_mode; int32_t reserved[8]; };
#define SICHEK_PORT_STAT_COUNTERS(X) \
    X(0, ub_glb_ipv4_pkt_cnt_rx) \
    X(1, ub_glb_ipv6_pkt_cnt_rx) \
    X(2, unic_ipv4_pkt_cnt_rx) \
    X(3, unic_ipv6_pkt_cnt_rx) \
    X(4, ub_clan_pkt_cnt_rx) \
    X(5, ub_umoc_ctph_cnt_rx) \
    X(6, ub_umoc_ntph_cnt_rx) \
    X(7, ub_mem_pkt_cnt_rx) \
    X(8, unknown_pkt_cnt_rx) \
    X(9, drop_ind_cnt_rx) \
    X(10, err_ind_cnt_rx) \
    X(11, to_host_pkt_cnt_rx) \
    X(12, to_imp_pkt_cnt_rx) \
    X(13, to_mar_pkt_cnt_rx) \
    X(14, to_link_pkt_cnt_rx) \
    X(15, to_noc_pkt_cnt_rx) \
    X(16, route_err_cnt_rx) \
    X(17, out_err_cnt_rx) \
    X(18, length_err_cnt_rx) \
    X(19, rx_busi_flit_num) \
    X(20, rx_send_ack_flit) \
    X(21, ub_glb_ipv4_pkt_cnt_tx) \
    X(22, ub_glb_ipv6_pkt_cnt_tx) \
    X(23, unic_ipv4_pkt_cnt_tx) \
    X(24, unic_ipv6_pkt_cnt_tx) \
    X(25, ub_clan_pkt_cnt_tx) \
    X(26, ub_umoc_ctph_cnt_tx) \
    X(27, ub_umoc_ntph_cnt_tx) \
    X(28, ub_mem_pkt_cnt_tx) \
    X(29, unknown_pkt_cnt_tx) \
    X(30, drop_ind_cnt_tx) \
    X(31, err_ind_cnt_tx) \
    X(32, lpbk_ind_cnt_tx) \
    X(33, out_err_cnt_tx) \
    X(34, length_err_cnt_tx) \
    X(35, tx_busi_flit_num) \
    X(36, tx_recv_ack_flit) \
    X(37, retry_req_sum) \
    X(38, retry_ack_sum) \
    X(39, crc_error_sum) \
    X(40, core_mib_rxpausepkts) \
    X(41, core_mib_txpausepkts) \
    X(42, core_mib_rxpfcpkts) \
    X(43, core_mib_txpfcpkts) \
    X(44, core_mib_rxbadpkts) \
    X(45, core_mib_txbadpkts) \
    X(46, core_mib_rxbadoctets) \
    X(47, core_mib_txbadoctets) \
    X(48, rxdma_icrc_err_cnt_queue_0) \
    X(49, rxdma_icrc_err_cnt_queue_1) \
    X(50, rxdma_icrc_err_cnt_queue_2) \
    X(51, rxdma_icrc_err_cnt_queue_3)

struct dcmi_port_pkt_stats_info {
    int port_mode;
#define SICHEK_PORT_STAT_FIELD(i, name) unsigned long long name;
    SICHEK_PORT_STAT_COUNTERS(SICHEK_PORT_STAT_FIELD)
#undef SICHEK_PORT_STAT_FIELD
    unsigned long long reserved[12];
};
enum {
    SICHEK_PORT_STAT_COUNTER_COUNT = 0
#define SICHEK_PORT_STAT_COUNT_ONE(i, name) + 1
    SICHEK_PORT_STAT_COUNTERS(SICHEK_PORT_STAT_COUNT_ONE)
#undef SICHEK_PORT_STAT_COUNT_ONE
};
#define SICHEK_PORT_STAT_OFFSET_CHECK(i, name) \
    _Static_assert(offsetof(struct dcmi_port_pkt_stats_info, name) == 8 + 8 * (i), #name " offset");
SICHEK_PORT_STAT_COUNTERS(SICHEK_PORT_STAT_OFFSET_CHECK)
#undef SICHEK_PORT_STAT_OFFSET_CHECK
_Static_assert(SICHEK_PORT_STAT_COUNTER_COUNT == 52, "dcmi_port_pkt_stats_info counter count");
_Static_assert(offsetof(struct dcmi_port_pkt_stats_info, reserved) == 8 + 8 * SICHEK_PORT_STAT_COUNTER_COUNT, "reserved offset");
_Static_assert(sizeof(struct dcmi_port_pkt_stats_info) == 8 + 8 * SICHEK_PORT_STAT_COUNTER_COUNT + 96, "dcmi_port_pkt_stats_info ABI");
struct dcmi_board_info { uint8_t data[16]; };
struct dcmi_chip_info_v2 { uint8_t data[132]; };
struct dcmi_elabel_info { uint8_t data[1280]; };
struct dcmi_die_id { uint8_t data[20]; };
struct dcmi_multi_utilization_info {
    uint32_t aic_util;
    uint32_t aiv_util;
    uint32_t aicore_util;
    uint32_t npu_util;
    uint32_t reserved[8];
};
struct dcmi_dms_fault_event { uint8_t data[352]; };
struct dcmi_event { uint8_t data[360]; };

_Static_assert(NDIE == 0 && VDIE == 1 && DDIE == 2 && INVALID_DIE == 3, "dcmi_die_type enum values");
_Static_assert(DCMI_DMS_FAULT_EVENT == 0 && DCMI_EVENT_TYPE_MAX == 1, "dcmi_event_type enum values");
_Static_assert(sizeof(struct dcmi_ecc_info) == 28, "dcmi_ecc_info ABI");
_Static_assert(offsetof(struct dcmi_ecc_info, enable_flag) == 0, "ecc enable_flag offset");
_Static_assert(offsetof(struct dcmi_ecc_info, single_bit_error_cnt) == 4, "ecc single_bit_error_cnt offset");
_Static_assert(offsetof(struct dcmi_ecc_info, double_bit_error_cnt) == 8, "ecc double_bit_error_cnt offset");
_Static_assert(offsetof(struct dcmi_ecc_info, total_single_bit_error_cnt) == 12, "ecc total_single_bit_error_cnt offset");
_Static_assert(offsetof(struct dcmi_ecc_info, total_double_bit_error_cnt) == 16, "ecc total_double_bit_error_cnt offset");
_Static_assert(offsetof(struct dcmi_ecc_info, single_bit_isolated_pages_cnt) == 20, "ecc single_bit_isolated_pages_cnt offset");
_Static_assert(offsetof(struct dcmi_ecc_info, double_bit_isolated_pages_cnt) == 24, "ecc double_bit_isolated_pages_cnt offset");
_Static_assert(sizeof(struct dcmi_hbm_info) == 32, "dcmi_hbm_info ABI");
_Static_assert(sizeof(struct dcmi_ub_port_info) == 8, "dcmi_ub_port_info ABI");
_Static_assert(sizeof(struct dcmi_port_info) == 44, "dcmi_port_info ABI");
_Static_assert(sizeof(struct dcmi_board_info) == 16, "dcmi_board_info ABI");
_Static_assert(sizeof(struct dcmi_chip_info_v2) == 132, "dcmi_chip_info_v2 ABI");
_Static_assert(sizeof(struct dcmi_elabel_info) == 1280, "dcmi_elabel_info ABI");
_Static_assert(sizeof(struct dcmi_die_id) == 20, "dcmi_die_id ABI");
_Static_assert(sizeof(struct dcmi_multi_utilization_info) == 48, "dcmi_multi_utilization_info ABI");
_Static_assert(offsetof(struct dcmi_multi_utilization_info, aic_util) == 0, "util aic offset");
_Static_assert(offsetof(struct dcmi_multi_utilization_info, aiv_util) == 4, "util aiv offset");
_Static_assert(offsetof(struct dcmi_multi_utilization_info, aicore_util) == 8, "util aicore offset");
_Static_assert(offsetof(struct dcmi_multi_utilization_info, npu_util) == 12, "util npu offset");
_Static_assert(sizeof(struct dcmi_dms_fault_event) == 352, "dcmi_dms_fault_event ABI");
_Static_assert(sizeof(struct dcmi_event) == 360, "dcmi_event ABI");

#endif
