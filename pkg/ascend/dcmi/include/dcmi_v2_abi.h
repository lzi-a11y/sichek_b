#ifndef SICHEK_DCMI_V2_ABI_H
#define SICHEK_DCMI_V2_ABI_H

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
struct dcmi_port_pkt_stats_info {
    int port_mode;
    unsigned long long ub_glb_ipv4_pkt_cnt_rx;
    unsigned long long ub_glb_ipv6_pkt_cnt_rx;
    unsigned long long unic_ipv4_pkt_cnt_rx;
    unsigned long long unic_ipv6_pkt_cnt_rx;
    unsigned long long ub_clan_pkt_cnt_rx;
    unsigned long long ub_umoc_ctph_cnt_rx;
    unsigned long long ub_umoc_ntph_cnt_rx;
    unsigned long long ub_mem_pkt_cnt_rx;
    unsigned long long unknown_pkt_cnt_rx;
    unsigned long long drop_ind_cnt_rx;
    unsigned long long err_ind_cnt_rx;
    unsigned long long to_host_pkt_cnt_rx;
    unsigned long long to_imp_pkt_cnt_rx;
    unsigned long long to_mar_pkt_cnt_rx;
    unsigned long long to_link_pkt_cnt_rx;
    unsigned long long to_noc_pkt_cnt_rx;
    unsigned long long route_err_cnt_rx;
    unsigned long long out_err_cnt_rx;
    unsigned long long length_err_cnt_rx;
    unsigned long long rx_busi_flit_num;
    unsigned long long rx_send_ack_flit;
    unsigned long long ub_glb_ipv4_pkt_cnt_tx;
    unsigned long long ub_glb_ipv6_pkt_cnt_tx;
    unsigned long long unic_ipv4_pkt_cnt_tx;
    unsigned long long unic_ipv6_pkt_cnt_tx;
    unsigned long long ub_clan_pkt_cnt_tx;
    unsigned long long ub_umoc_ctph_cnt_tx;
    unsigned long long ub_umoc_ntph_cnt_tx;
    unsigned long long ub_mem_pkt_cnt_tx;
    unsigned long long unknown_pkt_cnt_tx;
    unsigned long long drop_ind_cnt_tx;
    unsigned long long err_ind_cnt_tx;
    unsigned long long lpbk_ind_cnt_tx;
    unsigned long long out_err_cnt_tx;
    unsigned long long length_err_cnt_tx;
    unsigned long long tx_busi_flit_num;
    unsigned long long tx_recv_ack_flit;
    unsigned long long retry_req_sum;
    unsigned long long retry_ack_sum;
    unsigned long long crc_error_sum;
    unsigned long long core_mib_rxpausepkts;
    unsigned long long core_mib_txpausepkts;
    unsigned long long core_mib_rxpfcpkts;
    unsigned long long core_mib_txpfcpkts;
    unsigned long long core_mib_rxbadpkts;
    unsigned long long core_mib_txbadpkts;
    unsigned long long core_mib_rxbadoctets;
    unsigned long long core_mib_txbadoctets;
    unsigned long long rxdma_icrc_err_cnt_queue_0;
    unsigned long long rxdma_icrc_err_cnt_queue_1;
    unsigned long long rxdma_icrc_err_cnt_queue_2;
    unsigned long long rxdma_icrc_err_cnt_queue_3;
    unsigned long long reserved[12];
};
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
_Static_assert(sizeof(struct dcmi_port_pkt_stats_info) == 520, "dcmi_port_pkt_stats_info ABI");
_Static_assert(offsetof(struct dcmi_port_pkt_stats_info, drop_ind_cnt_rx) == 80, "drop_ind_cnt_rx offset");
_Static_assert(offsetof(struct dcmi_port_pkt_stats_info, retry_req_sum) == 304, "retry_req_sum offset");
_Static_assert(offsetof(struct dcmi_port_pkt_stats_info, crc_error_sum) == 320, "crc offset");
_Static_assert(offsetof(struct dcmi_port_pkt_stats_info, core_mib_rxpfcpkts) == 344, "pfc offset");
_Static_assert(offsetof(struct dcmi_port_pkt_stats_info, rxdma_icrc_err_cnt_queue_0) == 392, "icrc offset");
_Static_assert(offsetof(struct dcmi_port_pkt_stats_info, rxdma_icrc_err_cnt_queue_3) == 416, "icrc3 offset");
_Static_assert(offsetof(struct dcmi_port_pkt_stats_info, reserved) == 424, "reserved offset");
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
