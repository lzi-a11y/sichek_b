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
enum dcmi_die_type { DCMI_DIE_TYPE_DDIE = 0, DCMI_DIE_TYPE_NDIE = 1, DCMI_DIE_TYPE_VDIE = 2 };
enum dcmi_component_type { DCMI_COMPONENT_IMU = 8 };
enum dcmi_event_type { DCMI_EVENT_TYPE_FAULT = 0 };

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
    uint32_t port_mode;
    uint8_t data0[316];
    uint64_t crc_error_sum;
    uint8_t data1[16];
    uint64_t core_mib_rxpfcpkts;
    uint8_t data2[40];
    uint64_t rxdma_icrc_err_cnt_queue_0;
    uint8_t data3[24];
    uint8_t reserved[96];
};
struct dcmi_board_info { uint8_t data[16]; };
struct dcmi_chip_info_v2 { uint8_t data[132]; };
struct dcmi_elabel_info { uint8_t data[1280]; };
struct dcmi_die_id { uint8_t data[20]; };
struct dcmi_multi_utilization_info { uint8_t data[48]; };
struct dcmi_dms_fault_event { uint8_t data[352]; };
struct dcmi_event { uint8_t data[360]; };

_Static_assert(sizeof(struct dcmi_ecc_info) == 28, "dcmi_ecc_info ABI");
_Static_assert(sizeof(struct dcmi_hbm_info) == 32, "dcmi_hbm_info ABI");
_Static_assert(sizeof(struct dcmi_ub_port_info) == 8, "dcmi_ub_port_info ABI");
_Static_assert(sizeof(struct dcmi_port_info) == 44, "dcmi_port_info ABI");
_Static_assert(sizeof(struct dcmi_port_pkt_stats_info) == 520, "dcmi_port_pkt_stats_info ABI");
_Static_assert(offsetof(struct dcmi_port_pkt_stats_info, crc_error_sum) == 320, "crc offset");
_Static_assert(offsetof(struct dcmi_port_pkt_stats_info, core_mib_rxpfcpkts) == 344, "pfc offset");
_Static_assert(offsetof(struct dcmi_port_pkt_stats_info, rxdma_icrc_err_cnt_queue_0) == 392, "icrc offset");
_Static_assert(offsetof(struct dcmi_port_pkt_stats_info, reserved) == 424, "reserved offset");
_Static_assert(sizeof(struct dcmi_board_info) == 16, "dcmi_board_info ABI");
_Static_assert(sizeof(struct dcmi_chip_info_v2) == 132, "dcmi_chip_info_v2 ABI");
_Static_assert(sizeof(struct dcmi_elabel_info) == 1280, "dcmi_elabel_info ABI");
_Static_assert(sizeof(struct dcmi_die_id) == 20, "dcmi_die_id ABI");
_Static_assert(sizeof(struct dcmi_multi_utilization_info) == 48, "dcmi_multi_utilization_info ABI");
_Static_assert(sizeof(struct dcmi_dms_fault_event) == 352, "dcmi_dms_fault_event ABI");
_Static_assert(sizeof(struct dcmi_event) == 360, "dcmi_event ABI");

#endif
