# sichek 昇腾 ascend + ubnet 组件设计

评审稿 · 2026-12-24 · 代码基线 `main@ef20e61` · 目标机型 Ascend950DT，驱动 `25.1.rc3.2` · 取代 `2026-12-23-ascend-950dt-design.md`（单组件稿，`612c2a3`）。

## 1. 目标与范围

在昇腾 950DT 节点上新增两个 sichek 组件：

- `ascend` — NPU 设备健康，数据来自 DCMI v2。
- `ubnet` — 每卡 UB 端口的链路、速率、错误计数，以及 hrn5 网卡状态，数据来自 DCMI v2、`hccn_tool`、sysfs、`ethtool -S`。

交付 `sichek ascend`、`sichek ubnet` 两个 CLI、`all` 与 daemon 接入、Prometheus 指标、snapshot、K8s annotation。第一版做 P0 + P1；P2 不做：bit_err / su_ber / serdes 慢采样、link_stat 闪断、topology / URMA / EID 一致性、dmesg 规则、故障事件订阅、主动探测、npu-exporter 透传。

约束（用户已定）：

- infiniband 组件不修、华为上不启用。
- arm64 产物暂缓（但没有 arm64 产物整套跑不起来，属集群推广前置）。
- 两个组件在 user config 里默认关，不进 `DefaultComponents`。
- DCMI 采集放进程内，加 in-flight 守卫（§4.1；取代 12-23 稿的子进程方案）。

样本与测量环境：控制节点 `10.222.35.2`（CCE `kt-llm001`）→ 计算节点 `10.222.43.87`（hostname `hyperinstance-sjsbg-00008`，Huawei Cloud EulerOS 3.0 aarch64，kernel `6.6.0-72.0.0.76.r1893_127.hce3.aarch64`，192 CPU，1502 GB，8× Ascend950DT，驱动/CANN `25.1.rc3.2`，固件 `9.2.0.105.200`）。本文"实测"均指 2026-12-23 在该节点的只读结果；测量结束后节点仍为 8 卡、8 个 hrn5 全 ACTIVE、K8s Ready 8/8。mind-cluster 基线 `Ascend/mind-cluster@ce7dc9f`。

集群里没有 npu-exporter（只有 maos-node-agent、modelarts-metric-collector、huawei-npu-device-plugin 2.13.4、rdma-shared-dp-ds、node-exporter、smartctl-exporter），所以不采用透传方案。

## 2. 实测约束

以下每条都改变实现，多数与直觉相反；换驱动版本后须重测。

### 2.1 DCMI v2

| 事实 | 数据 | 实现要求 |
| --- | --- | --- |
| 必须只用 v2 | v1 `dcmi_init` 返回 -8255；v2 init 之后再调一次 v1 `dcmi_init`，`dcmiv2_get_device_list` 随后返回 `rc=0, n=0` | 绑定层不出现任何 v1 符号；单测断言绑定源码不含 v1 符号名 |
| "0 张卡"不等于掉卡 | 毒化后的返回值是成功 | 卡数为 0 时须与 `/sys/class/devdrv-class/davinci*` 交叉验证才判 `device_lost` |
| 健康态取值 | 8 卡 `boot_status=16`（`DCMI_SYSTEM_START_FINISH`，只有节点头文件有）、`health=0`；`network_health=6`（`DCMI_RDFX_DETECT_INIT`） | boot 正常集合 `{3, 16}`；network_health v1 不采 |
| health 是分级不是故障码 | mind-cluster npu-exporter：0 healthy、1 warning、2 alarm、3 critical、其它 unknown；`>= MaxInt32` 视为读失败；返回码 -8012（`NOT_REDAY`）视为掉卡 | 见 §6.1 `fault_code` |
| 结构体布局与 mind-cluster 不同 | `dcmi_port_pkt_stats_info`：节点 54 字段 / 520 B，`crc_error_sum`@320，`rxdma_icrc_err_cnt_queue_0`@392，`reserved`@424；mind-cluster 头文件 50 字段（同为 520 B，`reserved`@392）。0xAA 预填实验：驱动确实写了这 4 个 `rxdma_icrc_*`，`reserved` 未被触碰。`dcmi_ecc_info`：节点 28 B / 7 字段，mind-cluster 36 B / 9 字段 | 按节点版布局自写最小 ABI 头文件（§4.2） |
| 头文件许可 | `/usr/local/Ascend/driver/include/dcmi_interface_api.h`（3801 行，v1+v2 同文件）为 CANN Open Software License Agreement 2.0，Copyright (c) 2026 Huawei | 不整份拷入；自写最小头文件，只含用到的声明 |
| 延迟差异大 | 温度/功耗/电压/板信息/芯片信息/boot/elabel/die 身份 ≤50 µs；port_count 4 µs；port_list 2 µs；current_fault_event 88 µs；ECC 0.3 ms；health 11–17 ms；error_code_list 12 ms；error_info 8–80 ms；hbm_info 75–83 ms；端口包统计 47 ms/口；outband_channel_state 1.06 s | 快路径只放 ≤20 ms 的调用；hbm 与端口统计并行；outband 不采 |
| 跨卡并行有效，同卡无效 | 136 口串行 6.75 s → 每卡一线程 0.99 s；health+hbm ×4 串行 3.13 s → 8 线程 0.43 s；同卡两线程 851 ms → 1657 ms（无报错） | 并行度 = 每卡一个 goroutine |
| 950DT 不支持的 v2 接口（-8255） | `get_ub_port_link_status`、`get_device_netdev_list_info`、`get_device_pcie_error_cnt`、`get_device_pcie_info`、die_id 的 NDIE/VDIE | 不使用；符号缺失或 -8255 按"不支持"处理，不影响其它采集 |
| 利用率 | `get_device_utilization_rate`：type 0 → -8001，1 → -8255，2/3 → 0，4 → 12，5 → -8255；`get_device_multi_utilization_rate` rc=0（`aic_util/aiv_util/aicore_util/npu_util`） | 用 multi 接口，只上报 |
| EID 接口 | `get_eid_list_by_urma_dev_index` 的 `eid_cnt` 是 in/out，容量上限 32，传 0 得 -8004 | P2 才用 |

端口布局（每卡 `port_count=18`）：

- mode 0 的 17 个可用口：dev 0–3 = udie0 的 port 0–8 + udie1 的 port 0–7；dev 4–7 = udie0 的 port 0–7 + udie1 的 port 0–8。
- 第 18 个口 mode=2（dev 0–3 是 udie1/port8，dev 4–7 是 udie0/port8），`hccn_tool` 对它报 `target port is invalid`。
- 枚举必须走 `get_device_port_count` + `get_device_port_list_info` 并过滤 `port_mode == 0`，不能写死。

健康节点上的基线（不能当故障）：

| 数据 | 健康节点实测 |
| --- | --- |
| 端口计数绝对值（136 口合计） | `drop_ind_cnt_rx` 216340379551、`drop_ind_cnt_tx` 135979006566、`lpbk_ind_cnt_tx` 11712631、`retry_req_sum` 175、`retry_ack_sum` 137、`crc_error_sum` 68；其余 14 个错误/PFC 字段为 0 |
| 20 s 增量（136 口，20 个错误/PFC 字段） | 全部为 0；同期 `to_host_pkt_cnt_rx` +170765（32 口）、`rx_busi_flit_num` 126 口、`tx_busi_flit_num` 121 口 |
| `-g -bit_err` | 132 个有效口里 8 口 `st_fec_decoding_fail_num` 非零（0x1×5、0x5、0x9、0xe）；dev 0 的两个非零口（udie1/port1=0x1、udie1/port4=0x9）5 s 内不变；`st_fec_err_bit_num` 每口都在增长 |
| `-g -port_info` | `link_down_err`（0x204/0x302）与 `fec_err` 在每个健康口都非零，语义未确认 |
| `-g -link_stat` | `Time_Stamp` 为 1970，只能用 up/down 计数 |
| HBM | size 98304 MB、freq 4000、temp 40；usage 两次采样为 4896 MB 与 92221 MB |
| ECC（HBM） | 8 卡 enable=1，7 个计数全 0 |

结论：端口错误计数器只判增量，基线按 `(die_id, udie, port)` 建。`decoded_fail_block_num`、`link_down_err`、`fec_err`、`st_fec_*` 不作 v1 判据。HBM usage 只上报。

### 2.2 hccn_tool

路径 `/usr/local/Ascend/driver/tools/hccn_tool`（`/usr/bin/hccn_tool` 为软链）。`-g -version -i 0` 输出 `Network Driver Version: 25.1.rc3.2` / `Network Firmware Version: B2610_1816`。逐口命令必须带 `-u <udie> -p <port>`，只给 `-i` 报 `Invalid input`。

| 命令 | 单次 | 并发实测 | 用途 |
| --- | --- | --- | --- |
| `-g -dev_info -i N` | 1.15 s | 8 路并行 1.45–1.66 s，3 次均 17/17 UP | 快路径：一次拿全卡所有口的 Link Status |
| `-g -speed -i N -u U -p P` | 0.32 s | 136 口 cap16 6.5 s / cap32 3.9 s / cap64 2.3 s；132 个 normal，4 个 mode-2 口 invalid | 慢路径：Speed / Cap / Width / Status |
| `-g -bit_err` | 0.36 s | 136 口 cap32 5.3 s | P2 |
| `-g -link` / `-g -stat` / `-g -link_stat` | 0.36 / 0.36 / 0.41 s | 未测 | P2 |
| `-g -port_info` | 0.38 s | 17 路并发两次都只有 6/17 出数据，其余 `Other_Error: Please collect logs and contact Huawei engineers.`；串行 17/17 | 不使用 |

输出格式（解析依据）：

- `-g -dev_info` 首表列 `UDie ID | Port ID | Speed Ability(Gbps) | Port Type | Link Status | Media Type`，行如 `| 1 | 0 | 400 | UB | UP | Electrical |`；其后还有 IP / EID 表，解析只取首表。
- `-g -speed` 列为 `NPU | UDie | Port | Speed | Cap | Width | Status`，行如 `| 0 | 0 | 0 | 400 G | X4 | X4 | normal |`。

950DT 上不支持的子命令（`Unsupported operation` 或 `Other_Error`）：`-net_health`、`-pfc_stat`、`-lldp`、`-ip`、`-mac`、`-mtu`、`-gateway`、`-status`、`-pfc`、`-tc_cfg`、`-prio_tc`、`-shaping`、`-bond_attr`、`-cur_tc_buf`、`-ub_connect`、`-arp`、`-optical`、`-bandwidth`、`-vnic`、`-loopback`。

实现要求：`hccn.Runner` 接口 + 全局并发信号量（默认上限 32）；`exec.Cmd` 设 `SysProcAttr.Setpgid`、`Cancel` 杀进程组、`WaitDelay`、单次超时（默认 5 s）；输出里的 `Other_Error` / `Invalid input` 按调用失败处理，不做字符串猜测后重试。

### 2.3 sysfs / ethtool

- `/sys/class/infiniband/hrn5_0..7`：`state`=4: ACTIVE、`phys_state`=5: LinkUp、`rate`=`400 Gb/sec (8X HDR)`、`link_layer`=Ethernet、`gid_attrs/ndevs/0` → `ens0f0..ens1f3`、`node_guid`；`fw_ver` 为空；没有 `counters`、`hw_counters`、`hca_type`、`board_id`、`vpd`。
- netdev：`ens0f0-3`、`ens1f0-3` 均为 UP；`ethtool -i ens0f0` 显示 `driver: hinic5`、fw `30.1.1.72`、`bus-info: 00010`。同机另有 `ens0p0/1`、`ens1p0/1`（bond slave）和 `ipourma0..9`（operstate=unknown），都不经 hrn5 映射，不在本组件范围。
- `ethtool -S`：每口 460 个计数器，单口 3 ms，8 口并行 13 ms。ens0f0 上按 crc/err/drop/pause/pfc/discard/fifo/miss/timeout/reset/flap/down 匹配到的错误类计数器全为 0；8 口 20 s 差分的错误类段落无输出。
- `/sys/class/devdrv-class/davinci0..7`（major 507）与 `/dev/davinci0..7` 存在。

### 2.4 对现有骨架的约束

- `IsInfinibandExist()` 只看 `/sys/class/infiniband` 下有无条目，昇腾节点有 hrn5_* 所以返回 true，infiniband 组件会被拉起并 FAIL。昇腾节点的 user config 去掉 `infiniband` 段，或用 `-I infiniband`。
- spec 名推导 `extractClusterName()` 先读 `NODE_NAME`、否则 hostname，取到第一个非字母数字字符为止。本节点 CLI 下推出 `hyperinstance_spec.yaml`；DaemonSet 里 `NODE_NAME=spec.nodeName` 是 IP，推出 `10_spec.yaml`。两个都不对，所以两个组件都不走 `EnsureSpecFile`（§8.2）。
- `common.CompareVersion` 按 `.` 分段 `Atoi` 且忽略错误，`25.1.rc3.2` 的 `rc3` 变 0，`rc4` 会被判成低于 `rc3`。版本比较要另写（§6.1）。
- `service/info.go` 的 `setAnnotationsByItem` 没有 default 分支，漏加 case 会静默丢 issues。
- `updateAnnotations` 丢弃 `LevelInfo`，但 `cpu` / `nvidia` 的 `PrintInfo` 对任何 abnormal 都判 FAIL。两个组件的 `PrintInfo` 要按 `components/ovs` 的写法忽略 info 级（§9）。
- `common.LoadUserConfig` 找不到组件段时，`cpu` 直接返回错误、`transceiver` 用内置默认值。两个组件按 transceiver 的做法。

## 3. 组件与目录

```text
pkg/ascend/
  dcmi/                     cgo + dlopen(libdcmi.so)，只 dlsym dcmiv2_*
    include/dcmi_v2_abi.h   自写最小 ABI 头文件（§4.2）
  hccn/                     hccn_tool 子进程封装（dev_info / speed / version）
  sysfs/                    hrn5_*、/sys/class/net、/sys/class/devdrv-class
  ethtool/                  ethtool -S 解析
  faultcode/                //go:embed faultcode.json + Level()
components/ascend/          collector/ checker/ config/ metrics/ ascend.go
components/ubnet/           collector/ checker/ config/ metrics/ ubnet.go
cmd/command/component/      ascend.go  ubnet.go
```

组件结构沿用 `components/cpu/`：`common.Component` 实现、`common.CommonService`、`common.Check`、缓存环。`NewComponent` 用 `sync.Once` 单例。两个组件都不配事件规则，不建 `EventFilter`。

## 4. pkg/ascend

### 4.1 DCMI 绑定

- 加载：`dlopen(libPath, RTLD_LAZY|RTLD_GLOBAL)`，逐个 `dlsym`，cgo `LDFLAGS: -ldl`。不链接 `.so`，驱动升级不用重编。
- 路径：`SICHEK_ASCEND_DCMI_PATH` → `ldconfig -p` 解析 → `/usr/local/Ascend/driver/lib64/driver/libdcmi.so`。
- 初始化：只调 `dcmiv2_init`。任何情况下不调 v1 的 `dcmi_init`、`dcmi_get_*`。
- 符号：第一版只声明用到的 25 个 `dcmiv2_*`（含 `dcmiv2_init`，清单见 §5.1）。缺失符号在 Init 时记录，对应采集返回 `ErrUnsupported`，不让整个组件起不来。
- 错误码：`0` 成功；`-8001` 参数非法；`-8009` IOCTL 失败；`-8012` 设备未就绪（掉卡信号）；`-8255` 不支持；其余按头文件常量名映射。
- 进程内 in-flight 守卫：collector 持有 `{inFlight bool, last *Snapshot, lastSuccess time.Time}`。到点时若上一轮未结束，不启动新轮，返回上一轮快照并标 `Stale=true`；连续 stale 超过 3 个 query_interval 时 `collect` checker 报 Critical。C 调用不可被 ctx 取消，靠 `RunHealthCheckWithTimeout` 兜底。
- cgo 段 panic 可 recover；C 段 segfault 不可 recover（`components/common/helper.go` 已注明），记录为已知风险。

### 4.2 最小 ABI 头文件 `dcmi_v2_abi.h`

节点头文件是 CANN OSL 2.0，不整份拷入仓库；mind-cluster 那份是 Apache-2.0 但两处布局与节点不一致，也不拷。自己写一份只含用到的声明，按节点头文件布局：

- 结构体（12 个）：`dcmi_hbm_info` 32 B、`dcmi_ecc_info` 28 B、`dcmi_ub_port_info` 8 B、`dcmi_port_info` 44 B、`dcmi_port_pkt_stats_info` 520 B、`dcmi_board_info` 16 B、`dcmi_chip_info_v2` 132 B、`dcmi_elabel_info` 1280 B、`dcmi_die_id` 20 B、`dcmi_multi_utilization_info` 48 B、`dcmi_dms_fault_event` 352 B、`dcmi_event` 360 B。
- 枚举（5 个）：`dcmi_boot_status`（含 `DCMI_SYSTEM_START_FINISH = 16`）、`dcmi_device_type`、`dcmi_die_type`、`dcmi_component_type`、`dcmi_event_type`。
- 25 个 `dcmiv2_*` 原型，签名按节点头文件。
- 编译期断言：上列每个结构体的 `sizeof`；`dcmi_port_pkt_stats_info` 的 `port_mode`@0、`crc_error_sum`@320、`core_mib_rxpfcpkts`@344、`rxdma_icrc_err_cnt_queue_0`@392、`reserved`@424；`dcmi_ecc_info` 的 `single_bit_error_cnt`@4、`double_bit_isolated_pages_cnt`@24；`dcmi_chip_info_v2` 的 `npu_name`@100；`dcmi_hbm_info` 的 `memory_usage`@16、`temp`@24；`dcmi_dms_fault_event` 的 `severity`@10、`alarm_raised_time`@24、`event_name`@32；枚举宽度 4；错误码常量值。布局与驱动不符时编译即失败。
- 这些断言已用节点头文件在 amd64 与 aarch64 交叉编译器上编译通过。aarch64 只做了编译期验证，没有在 aarch64 上运行。
- 许可：字段名与类型是驱动 ABI 事实，自写声明不复制原注释与文本；提交前请负责人确认是否需要随附 CANN OSL 声明。

### 4.3 mock 边界

- `dcmi.Interface`：`Init`、`DeviceList`、`Health(dev)`（返回健康值与返回码）、`ErrorCodes(dev)`、`ErrorInfo(dev, code)`、`FaultEvents(dev)`、`Temperature`、`Power`、`Voltage`、`HBM`、`ECC`、`MultiUtil`、`BootStatus`、`BoardInfo`、`ChipInfo`、`Elabel`、`MainBoardID`、`DieID`、`ComponentVersion(dev, type)`、`PortList(dev)`、`PortPktStats(dev, udie, port)`、`DriverHealth`、`Versions`（dcmi 与 driver）、`DriverLibPath`。
- `hccn.Runner`：`DevInfo(ctx, dev)`、`Speed(ctx, dev, udie, port)`、`Version(ctx)`。
- 真实现与桩实现都实现这两个接口；checker 只吃 collector 产出结构体。

## 5. 采集与预算

### 5.1 ascend（每 30 s，8 卡并行，一轮 ≈ 0.12 s）

| 调用 | 延迟 | 用途 |
| --- | --- | --- |
| `dcmiv2_init` | 启动一次 | 初始化 |
| `get_device_list` | 2 µs | 枚举 |
| `get_dcmi_version` / `get_driver_version` | 1 µs / 51 µs | 版本（每轮一次） |
| `get_device_health` | 11–17 ms | 健康值与返回码 |
| `get_device_error_code_list` | 12 ms | 当前故障码（上限 128） |
| `get_device_current_fault_event` | 88 µs | 只采集上报（故障卡上内容未验证） |
| `get_device_error_info` | 8–80 ms/码 | 只对实际出现的码调用，缓冲 256 字节 |
| `get_device_temperature` / `power_info` / `voltage` | ≤50 µs | 观测 + 阈值 |
| `get_device_hbm_info` | 75–83 ms | 容量、用量、温度、带宽利用率 |
| `get_device_ecc_info(HBM)` | 0.3 ms | ECC 与隔离页 |
| `get_device_board_info` / `chip_info` / `elabel_info` / `mainboard_id` / `die_id(DDIE)` / `boot_status` | ≤40 µs | 身份、基线键、boot |
| `get_device_component_static_version(IMU)` | 未计时 | 固件版本，缓冲 ≥64 字节 |
| `get_device_multi_utilization_rate` | 未单独计时 | 只上报 |
| `get_driver_health` | 31 µs | 只上报 |

身份：`device` 标签用 DCMI 逻辑 ID（0–7）；`die_id` 十六进制与 elabel SN 进快照，用于诊断和基线键。K8s 分配 ID 到物理芯片的对应关系未在带作业节点上验证，v1 不用于判定。

### 5.2 ubnet 快路径（每 30 s，≈2.6 s）

阶段间串行、阶段内并行：

1. sysfs 读 hrn5_*：数量、`state`、`phys_state`、`rate`、`gid_attrs/ndevs/0`（毫秒级）。
2. DCMI 端口枚举（`port_count` + `port_list_info`，每卡 6 µs），过滤 `port_mode==0`。
3. DCMI 端口包统计 `get_port_pkt_stats_info`：每卡 17 口 × 47 ms，8 卡并行实测 0.99 s。
4. `hccn_tool -g -dev_info -i N` 8 路并行 ≈1.5 s，取每口 Link Status。
5. `ethtool -S` 8 口并行 ≈13 ms，取错误类计数器。

### 5.3 ubnet 慢路径（每 10 轮 ≈5 min）

- `hccn_tool -g -speed`：只跑步骤 2 枚举出的 136 口，并发上限 32，≈3.9 s；取 Speed / Cap / Width / Status。
- `hccn_tool -g -version -i 0`：网络驱动与固件版本，每轮一次，不入慢路径。

慢路径结果缓存到下一次慢路径执行；慢路径失败不清空上一份有效值，但 `collection_success{source="speed"}` 置 0。

### 5.4 增量采样

`hbm_ecc`、`ub_errors`、`ub_pfc` 判增量。daemon 模式用相邻两轮；one-shot 模式没有上一轮，所以对 ECC 与端口计数连采两次、间隔 `one_shot_delta_window`（默认 10 s），第二次只重采这两项。

### 5.5 超时

- `ubnet` 一轮（含慢路径）≈7 s；one-shot 含增量窗口 ≈17 s。`ascend` ≈0.12 s；one-shot ≈10 s。query_interval 默认 30 s。
- one-shot `sichek ubnet` 用独立常量 `consts.UbnetCmdTimeout = 60 * time.Second`（理由同 `TransceiverCmdTimeout`）；`sichek ascend` 用 `CmdTimeout` 30 s。`all` 走 `AllCmdTimeout` 60 s。
- `hccn_tool` 单次超时 5 s；`ethtool` 单次 3 s。

## 6. Checker

两个组件各有一个 `collect` checker，与硬件 checker 分开，保证"采集失败"不会被写成硬件故障。ErrorName 全局唯一（annotation 按 ErrorName 去重）。

### 6.1 ascend

| checker | ErrorName | ID | 判据 | level | 期 |
| --- | --- | --- | --- | --- | --- |
| `device_lost` | `NPUDeviceLost` | 4601 | DCMI 卡数 < spec `device_count`，且 sysfs davinci 数也 < spec 才报；两者不等或无法验证时报 `NPUCollectionFailed`，不报掉卡 | Critical | P0 |
| `fault_code` | `NPUFaultCode` | 4602 | 逐码查表，取最高级；规则见下 | 见 §7 | P1 |
| `temperature` | `NPUTemperatureHigh` | 4603 | 超 spec 阈值；未配只观测（`Status=normal`，`Curr` 带数值） | Warning / Critical | P1 |
| `power_voltage` | `NPUPowerVoltageAbnormal` | 4604 | 功耗或电压超 spec 范围；未配只观测 | Warning | P1 |
| `hbm_ecc` | `NPUHBMECCError` | 4605 | `total_double_bit_error_cnt` 或 `double_bit_isolated_pages_cnt` 增量 > 0 → Critical；`total_single_bit_error_cnt` 增量 > spec 阈值 → Warning；首个样本只建基线，计数下降视为基线重置 | Critical / Warning | P1 |
| `software` | `NPUSoftwareVersionLow` | 4606 | 驱动版本或 IMU 固件低于 spec；专用比较器 | Warning | P1 |
| `boot` | `NPUBootIncomplete` | 4607 | `boot_status` 不在 `{3, 16}` | Critical | P1 |
| `collect` | `NPUCollectionFailed` | 4608 | 库加载或 Init 失败、连续 stale 超 3 轮、health / error_code_list / hbm / ecc 对全部设备失败 | Critical | P0 |

`fault_code` 规则：

- `get_device_health` 返回 -8012：按掉卡码 `0x40F84E00` 查表（RestartNPU → Fatal）。
- 返回码正常时，健康值只决定下限：0 → info，1 → Warning，2/3 → Critical，其它 → Critical。错误码列表逐码查表，组件级取最大值。列表为空但健康值非 0 时仍报，`Detail` 写 `health=<n>，错误码列表为空`。
- `Detail` 对每个实际出现的码附 `get_device_error_info` 描述。
- `Device` 为逗号分隔的逻辑 ID。

`software` 的比较器：按 `.` 分段，每段解析为"数字前缀 + 可选预发布标签"，标签序 `dev < alpha < beta < rc < 正式`；`25.1.rc3.2 < 25.1.rc4.1 < 25.1.0`。解析失败时该 checker 报 Warning，`Detail` 给原始串。

ECC 的 `*_error_cnt` 与 `total_*_error_cnt` 语义头文件没有注释。v1 用 `total_*` 判增量，非 total 的两个计数只上报；两者不一致时 `Detail` 并列给出。

### 6.2 ubnet

| checker | ErrorName | ID | 判据 | level | 期 |
| --- | --- | --- | --- | --- | --- |
| `ub_lost` | `UBDeviceLost` | 4701 | hrn5 数 < spec `hrn5_count`；或任一卡可用口数 ≠ spec `ports_per_device` | Critical | P0 |
| `ub_link` | `UBPortDown` | 4702 | `-g -dev_info` 中全节点 down 口总数：1 → Warning，≥2 → Critical；全部口 down → Critical。`Device` 列出 `dev/udie/port` | Warning / Critical | P0 |
| `ub_speed` | `UBPortSpeedDegraded` | 4703 | Status ≠ normal 或 Speed < spec `min_speed_gbps` → Critical；Width < Cap → Warning | Critical / Warning | P1 |
| `ub_errors` | `UBPortErrors` | 4704 | 端口统计增量，11 个字段任一 > 0 → Warning；单轮增量超 spec 阈值 → Critical（默认不配阈值） | Warning / Critical | P1 |
| `ub_pfc` | `UBPortPFC` | 4705 | 4 个 PFC/pause 字段增量 > 0 → Warning；spec `check_pfc: false` 可关 | Warning | P1 |
| `ub_nic` | `UBNicAbnormal` | 4706 | hrn5 `state`≠ACTIVE 或 `phys_state`≠LinkUp → Critical；对应 netdev operstate 为 `down` / `lowerlayerdown` → Critical（`unknown` 不判）；`ethtool -S` 错误类计数增量 > 0 → Warning | Critical / Warning | P1 |
| `collect` | `UBCollectionFailed` | 4707 | sysfs 或 DCMI 端口枚举失败、`hccn_tool` 不可执行或全部调用失败、连续 stale 超 3 轮 | Critical | P0 |

`ub_errors` 判定的 11 个字段（实测绝对值为 0 或 68、20 s 增量为 0）：`crc_error_sum`、`route_err_cnt_rx`、`out_err_cnt_rx`、`length_err_cnt_rx`、`err_ind_cnt_rx`、`out_err_cnt_tx`、`length_err_cnt_tx`、`core_mib_rxbadpkts`、`core_mib_txbadpkts`、`core_mib_rxbadoctets`、`core_mib_txbadoctets`。

`ub_pfc` 判定的 4 个字段（实测增量为 0）：`core_mib_rxpfcpkts`、`core_mib_txpfcpkts`、`core_mib_rxpausepkts`、`core_mib_txpausepkts`。

只上报不判定：`drop_ind_cnt_rx/tx`、`lpbk_ind_cnt_tx`、`retry_req_sum`、`retry_ack_sum`（健康基线非零）；`err_ind_cnt_tx`、`rxdma_icrc_err_cnt_queue_0..3`（未做增量验证）；`st_fec_*`（随 `-g -bit_err` 放 P2）。

`ub_pfc` 是唯一对负载敏感的判据：pause/PFC 在正常拥塞下也会增长，需在带作业节点上验证后再决定是否默认开。

## 7. 故障码与 level 映射

码表来自 mind-cluster `component/ascend-common/faultdetection/npu/config/data/faultCode.json`（Apache-2.0，9.7 KB，sha256 `80c5f2e964be372009f397420017d2cc9ed5b03a910ae61e795b53f5ad8993e5`），`//go:embed` 进二进制；节点上没有 `/usr/local/faultCode.json`。8 组共 821 码，组间无重复：NotHandle 141、RestartRequest 34、RestartBusiness 24、FreeRestartNPU 27、RestartNPU 166、SeparateNPU 215、PreSeparateNPU 200、SubHealth 14。

| 华为分级 | sichek level |
| --- | --- |
| SeparateNPU / PreSeparateNPU | Critical |
| RestartNPU / RestartBusiness / RestartRequest | Fatal |
| FreeRestartNPU | Critical |
| SubHealthFault | Warning |
| NotHandleFault | Info（不产生 issue） |
| 未收录码 | Critical，`Suggestion` 提示补充码表 |

三个实现细节：

- **链路 down 码不能照表映射**。`0x81078603`、`0x81B18603`、`0x81078607` 在表里是 NotHandleFault（已核对分组）。device-plugin 用 `UBSeparateFaultReportWindow = 600` s 窗口把它们升级为派生码 `0x020001002`（Separate）、`0x020000002`（SubHealth）、`0x110001024`（PreSeparate）、`0x110000002`（SubHealth）。sichek 不做窗口升级，改由 `ub_link` 按 down 口数定级。
- **超 32 位码**：`0x200001002`、`0x110001024`、`0x110000002` 超过 `unsigned int`，不可能从 `get_device_error_code_list` 返回。解析码表不能假定 8 位。`0x200001002`（HangFaultCode，NotHandle）与 `0x020001002`（Separate）数值不同，不要混淆。
- **覆盖表**：spec `fault_code_overrides: {"<code hex>": "<level>"}` 优先于内置码表，用于 950DT 专属码、码表滞后或现场降级。

## 8. 配置与 spec

### 8.1 user config

昇腾节点自备，不改仓库的 `config/default_user_config.yaml`。缺段时用组件内置默认值。

```yaml
ascend:
  enable: true
  query_interval: 30s
  cache_size: 5
  enable_metrics: true
  one_shot_delta_window: 10s
  ignored_checkers: []
ubnet:
  enable: true
  query_interval: 30s
  slow_query_interval: 5m
  cache_size: 5
  enable_metrics: true
  one_shot_delta_window: 10s
  hccn_timeout: 5s
  hccn_max_parallel: 32
  ignored_checkers: []
```

两个组件都不进 `consts.DefaultComponents`，NVIDIA 集群行为不变。`enable: true` 走现有 `EnabledOptInComponents` 路径，`-E ascend,ubnet` 同样可用。昇腾节点上还要去掉 `infiniband` 段或加 `-I infiniband`（§2.4）。

### 8.2 硬件 spec

```yaml
ascend:
  Ascend950DT:
    device_count: 8
    driver_version: ">=25.1.rc3.2"
    firmware_version: ">=9.2.0.105.200"
    temperature: {}            # warning_c / critical_c，未配则只观测
    power: {}                  # max_w，未配则只观测
    voltage: {}                # min_v / max_v，未配则只观测
    hbm_ecc:
      single_bit_delta_per_interval: 0   # >0 时 Warning，0 表示不判
    fault_code_overrides: {}
ubnet:
  Ascend950DT:
    hrn5_count: 8
    ports_per_device: 17
    min_speed_gbps: 400
    nic_driver: hinic5
    check_pfc: true
    ub_error_critical_delta: 0   # 单轮增量阈值，0 表示不判
```

- 键是 `chip_name`（本机型 `Ascend950DT`），带 `default` 回退。
- 加载只读：`LookupSpec(file, chipName)` 先读 `-s` 指向文件的对应段，没有则用 `//go:embed` 的内置默认。不调 `EnsureSpecFile`，不下载、不回写。`all` / daemon 仍会调 `spec.EnsureSpecFile` 解析 canonical 路径，这一步可能用 OSS 或 `-s` 覆盖 `/var/sichek/config/default_spec.yaml`（已知行为），所以组件只读传入的路径。
- 温度、功耗、电压阈值 v1 不填：没有厂商依据。
- 固件取 IMU（component type 8）。type 8/9/11 读数都是 `9.2.0.105.200`，与 npu-smi 的 Firmware Version 一致；哪个是"固件"仍需厂商确认。

## 9. 骨架接入

- `consts/consts.go`：`ComponentIDAscend = "19"`、`ComponentNameAscend = "ascend"`、`ComponentIDUbnet = "20"`、`ComponentNameUbnet = "ubnet"`；checker ID 4601–4608、4701–4707；`UbnetCmdTimeout = 60 * time.Second`。
- `pkg/utils/linux.go`：`IsAscendNPUExist()` — `/dev/davinci0` 或 `/sys/class/devdrv-class/davinci0` 存在。
- `cmd/command/component/all.go` 的 `NewComponent` 加两个 case，门控放在 `NewComponent` 内（同 nvidia），`all` 与 daemon 的循环不改。
- 新增 `cmd/command/component/ascend.go`、`ubnet.go`（仿 `cpu.go` / `nvidia.go`，`-c` / `-s` / `-v` / `-i`），在 `cmd/command/command.go` 注册。`ubnet` 不设别名，现有单字母别名已占满。
- `service/info.go`：`nodeAnnotation` 加 `Ascend`、`Ubnet`（json `ascend` / `ubnet`），`getAnnotationsByItem` 与 `setAnnotationsByItem` 两个 switch 都加 case。
- `PrintInfo`：通过判定用 `!(Status==abnormal && Level != info)`（同 `components/ovs`），否则 NotHandle 码会让 CLI 恒 FAIL。
- 指标：`GaugeVecMetricExporter` 自动追加 `node` 标签并 `MustRegister`；每轮先 `ResetMetric` 清掉消失的设备或端口，再写本轮值；数值写入前过 finite 兜底（`IsNaN` / `IsInf` → 0），避免 `snapshot.json` 被 `-inf` 顶垮。
- daemon 里 checker 结果由 `service/daemon.go` 统一导出为 `sichek_<Item>_<ErrorName>`，标签取 `CheckerResult` 的 json 字段（含 `device`、`level`），不需要组件自己再导一遍。
- snapshot：`components["ascend"]`、`components["ubnet"]` 放 collector 快照；issues 走 annotation 字段。
- 打包：码表、默认 spec、ABI 头文件都 embed 进二进制，`.goreleaser.yaml` 无需新增条目。

## 10. 指标

全名 = `sichek_ascend_` 或 `sichek_ubnet_` + 下表名字，所有序列含 `node`。`device` 为 DCMI 逻辑 ID。

| 指标 | 标签 | 说明 |
| --- | --- | --- |
| `device_count`、`device_count_expected` | — | 成功枚举数、spec 基线 |
| `health_code`、`fault_code_count` | device | 厂商原始健康值、当前故障码数量 |
| `temperature_celsius`、`power_watts`、`voltage_volts` | device | 功耗原值 ×0.1；电压原值 ×0.01（raw 77 ↔ npu-smi 0.77 V） |
| `hbm_total_mib`、`hbm_used_mib`、`hbm_temperature_celsius` | device | |
| `hbm_ecc_errors{scope,kind}`、`hbm_isolated_pages{kind}` | device | `scope=current`（非 total 计数）或 `lifetime`（total 计数），`kind=single_bit` / `double_bit` |
| `aic_utilization_percent`、`aiv_utilization_percent`、`aicore_utilization_percent`、`npu_utilization_percent` | device | 来自 multi utilization |
| `collection_success{source}`、`last_success_timestamp_seconds{source}` | source | ascend 的 source ∈ `inventory,health,fault,ecc,telemetry`；部分失败记 0 |
| `port_up`、`port_speed_gbps`、`port_lane_width` | device,udie,port | `-g -dev_info` / `-g -speed` |
| `port_counter{device,udie,port,counter}` | device,udie,port,counter | 端口包统计：20 个错误/PFC 字段 + 6 个流量字段 |
| `hrn5_up`、`hrn5_rate_gbps` | port（`hrn5_0`） | sysfs |
| `nic_counter{port,counter}` | port,counter | `ethtool -S` 错误类计数器子集 |
| `collection_success{source}`、`last_success_timestamp_seconds{source}` | source | ubnet 的 source ∈ `sysfs,ports,counters,link,speed,nic` |

每轮只发布本轮读到的设备和端口；字段读取失败时该序列不发布，并把对应 `collection_success` 置 0。

## 11. 测试

- **桩库**：按 `SICHEK_ASCEND_DCMI_PATH` 编一个只导出 25 个 `dcmiv2_*` 的 `libdcmi.so`，返回表驱动结果，覆盖掉卡、-8012、错误码、ECC 增长、端口 down、枚举返回 0 张卡等正例。`hccn_tool` 用桩脚本，`SICHEK_ASCEND_HCCN_PATH` 覆盖路径。没有故障卡也能跑全部 checker 分支。
- **绑定单测**：断言 `pkg/ascend/dcmi` 源码不含 v1 符号名；ABI 断言在 amd64 与 arm64 都编过；库缺失、符号缺失、返回 -8255 / -8012 / -8001 的错误映射。
- **码表单测**：821 个码都有 level；未收录码为 Critical；9 位码可解析；`0x200001002` 与 `0x020001002` 不混淆；overrides 覆盖内置。
- **checker 单测**：表驱动；增量基线（首样本只建基线、计数下降重置、one-shot 双采样）；info 级不产生 annotation、不让 `PrintInfo` 判 FAIL。
- **假 sysfs**：`unshare -m` + bind-mount 验证 hrn5 消失、davinci 减少。枚举与 sysfs 两个来源都要测错位场景。
- **现场**：10.222.43.87 上 `sichek ascend`、`sichek ubnet` 与 `npu-smi`、`hccn_tool`、sysfs 同时段对照；daemon 用 `SICHEK_CONFIG_DIR=/tmp/...`、关 reporter、snapshot 指 `/tmp`；soak 1 小时看误报与耗时。

## 12. 分期与验收

| 阶段 | 内容 | 验收 |
| --- | --- | --- |
| P0 | `pkg/ascend` + 两个 collector + metrics + snapshot；checker：`device_lost`、`ub_lost`、`ub_link`、两个 `collect` | 节点上 `sichek ascend` 显示 8 卡，`sichek ubnet` 显示 8×17 口全 UP，与 `npu-smi info -m`、`-t health`、`hccn_tool -g -dev_info`、sysfs 一致；桩库正例全部触发；单轮耗时 ascend ≤0.5 s、ubnet ≤4 s |
| P1 | 码表与 level 映射、`fault_code` / `temperature` / `power_voltage` / `hbm_ecc` / `software` / `boot`、`ub_speed` / `ub_errors` / `ub_pfc` / `ub_nic`；annotation 与 `snapshot.issues` 接入 | 桩快照断言 CLI、checker、Prometheus 一致；连续输入 8→7→8 卡、400→降速→恢复、错误码多条→清除，验证告警恢复与陈旧序列删除；`go test ./...` 通过；无 DCMI 环境上 `sichek all` 照常 |
| P2（不做） | bit_err / su_ber / serdes 慢采样、link_stat 闪断、topology / URMA / EID、dmesg 规则、故障事件订阅、主动探测、npu-exporter 透传、arm64 产物 | — |

## 13. 风险与未决

- **掉卡级别不统一**：`device_lost`（卡数少于 spec）是 Critical，`fault_code` 里的掉卡码 `0x40F84E00` 按表是 Fatal。同一物理事件取决于驱动从哪个接口体现。需要统一时用 `fault_code_overrides` 调级，或改 `device_lost`。请确认取哪种。
- **没有故障卡**：阳性路径全靠桩。真实掉卡、错误码、降速样本需要硬件团队提供；`-g -dev_info` 的 down 口形态未见过。
- **没有带作业的样本**：重传、drop、PFC、`decoded_fail_block_num` 在负载下的行为未知。
- **健康基线节点本身不安静**：10.222.43.87 的 `ipourma0` 自 uptime 188919 s 起有 2521 条 `Transmit timeout`（`queue stopped` 22690 条），测量期间仍在增长；只涉及 ipourma0，npu-smi / DCMI / hccn_tool 全健康。成因未定，建议单独找华为确认。P2 的 dmesg 规则不能按"健康节点零命中"设计。
- **错误事件内容未验证**：`get_device_current_fault_event` 在健康卡上返回 0 条，字段含义只来自头文件，v1 只上报。
- **阈值缺失**：温度、功耗、电压、错误增量速率均无厂商基线。
- **许可**：自写 `dcmi_v2_abi.h` 的声明边界需负责人确认。
- **部署**：arm64 产物（deb 与镜像）是集群推广前置，本次不做。昇腾节点上其余默认组件（ethernet、gpfs、transceiver、lldp 等）的行为未验证，`sichek all` 现场验收时逐个确认。
- **进程内 cgo segfault 不可 recover**：与 `components/common/helper.go` 的限制相同。

## 依据

- 本仓库：`cmd/command/component/{all,common,cpu,nvidia}.go`、`cmd/command/daemon/run.go`、`components/common/{component,checker,collector,config,spec,helper}.go`、`components/cpu/cpu.go`、`components/ovs/ovs.go`、`service/{info,daemon}.go`、`metrics/{common,prometheus}.go`、`consts/consts.go`、`config/default_spec.yaml`。
- 昇腾：`Ascend/mind-cluster@ce7dc9f` 的 `component/ascend-common/devmanager/dcmi/dcmi_v2.go`、`component/ascend-common/devmanager/hccn/hccn_tool.go`、`component/ascend-common/faultdetection/npu/`（`adapter/dcmi_reader.go`、`collect/{card,ub}_diff_source.go`、`config/data/faultCode.json`）、`component/ascend-device-plugin/pkg/common/fault_code.go`、`component/npu-exporter/collector/metrics/collector_for_npu.go`；节点 `/usr/local/Ascend/driver/include/dcmi_interface_api.h`（驱动 25.1.rc3.2）。
