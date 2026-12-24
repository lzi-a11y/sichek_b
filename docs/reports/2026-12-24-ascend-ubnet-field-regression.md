# Ascend950DT ascend/ubnet 真机验收报告

日期：2026-12-24

代码分支：feature/ascend-ubnet

验收节点：10.222.32.193，Huawei Cloud EulerOS 3.0，aarch64，Ascend950DT，8 张卡，驱动/CANN 25.1.rc3.2

执行方式：通过控制节点的 Kubernetes API，在该节点现有的 huawei-npu-device-plugin 特权 Pod 内运行 ARM64 构建产物。该 Pod 已挂载 /dev、/usr/local/Ascend 和 npu-smi。验收未修改节点配置和 Kubernetes 资源。

## 结果

| 命令 | 结果 | 观测 |
|---|---|---|
| sichek ascend -v | PASS | 8/8 NPU，设备 0–7，健康值均为 0，耗时约 208 ms |
| sichek ubnet -v | PASS | 136 个 UB mode 0 端口，8 个 hrn5，链路全部通过，首轮包含 speed 查询，耗时约 8.7 s |

Ascend 输出的逐卡健康结果与现场 DCMI/npu-smi 健康状态一致。UBNet 的 136 个端口对应每卡 17 个 mode 0 端口，hccn_tool 的 dev_info 结果为 UP，sysfs 的 hrn5 链路为 ACTIVE。

## 现场修正

首次 UBNet 运行暴露了两个适配问题。节点版 dcmi_port_info 的布局是 udie_id、port_id、port_mode、reserved，和初始最小 ABI 声明不同。hccn_tool 的 dev_info 首表前有分隔线，解析器不能在分隔线处结束。修正后重新构建并复测，136 个端口全部被识别，命令 PASS。

## 已知范围

- 本次运行在现有特权 device-plugin Pod 内完成，尚未部署 sichek DaemonSet。
- 端口错误计数已采集，现场节点没有注入故障，未验证非零错误告警。
- Pod 内没有加入长期运行配置，未进行一小时 daemon soak。
- 完整 ARM64 deb、镜像和 Helm 部署仍属于集群推广阶段。

---

# 修复轮真机复验（2026-12-24，commit `9febcb0`）

上面是 codex 首版（`9c38ca1`）的验收。本节是评审后 6 轮修复（失败路径、one-shot 二次采样、dcmi 绑定、指标、许可头）完成后的复验。

节点：`hyperinstance-sjsbg-00008`（10.222.43.87），Huawei Cloud EulerOS 3.0，aarch64，kernel 6.6.0-72.0.0.76.r1893_127.hce3.aarch64，glibc 2.38，8× Ascend950DT，驱动/CANN 25.1.rc3.2，IMU 固件 9.2.0.105.200。

构建：`GOOS=linux GOARCH=arm64 CGO_ENABLED=1 CC=aarch64-linux-gnu-gcc go build -buildvcs=false -o sichek-arm64 ./cmd`，67 MB，md5 `da554555709845a7bbdffd2e45401d36`（构建产物不保证可复现：cgo 把构建路径编进 DWARF，换目录或工具链 md5 会变），最高需要 GLIBC_2.34。

执行方式：在宿主机上直接运行 `/tmp/sichek-test/sichek-arm64`（不在 Pod 内），配置隔离到 `/tmp/sichek-test/cfg`。节点上预装的生产 daemon（`sichek-ascend.service`，19091）全程未动。

## one-shot

| 命令 | 结果 | 观测 |
|---|---|---|
| `sichek ascend -c <隔离配置>` | PASS（rc=0，10 s） | 8/8 卡，health 全 0，boot=16，ECC 全 0，8 个 checker 全 PASS |
| `sichek ubnet -c <隔离配置>` | PASS（rc=0，20 s） | 136/136 口 UP，136/136 ≥400 Gbps，hrn5 8/8 ACTIVE+LinkUp，7 个 checker 全 PASS |

耗时与设计预算一致（ascend ≈10 s、ubnet ≈17–20 s，含 `one_shot_delta_window` 10 s 的二次采样）。`software` checker 在健康节点 PASS（驱动 25.1.rc3.2、固件 9.2.0.105.200 均不低于 spec 基线）。

## 负例与配置开关

| 场景 | 结果 |
|---|---|
| `-i software,hbm_ecc` | 输出只剩 6 个 checker，`ignored_checkers` 生效 |
| spec 写 `driver_version: ">=25.1.rc3.2.B031"` | 节点仍 PASS；只打一条 `level=warning … checker=software` 的 spec 配置错误日志，不产生节点告警 |
| spec 写 `device_count: 9`（DCMI 与 sysfs 都是 8） | `NPUDeviceLost` CRITICAL（设计稿 §6.1 写 Critical；此时这一版曾一度报 FATAL，见文末已改回），进程 rc=255 |

## daemon

启动：`systemd-run --unit=sichek-test --collect --setenv=SICHEK_CONFIG_DIR=/tmp/sichek-test/cfg … daemon run -E ascend,ubnet -c <隔离配置> -s <隔离 spec> -p 19191 -f <隔离日志> -l info`

- 日志无 warning / error / panic。单轮耗时：ascend 0.57 s，ubnet 8.3 s（含慢路径首轮）。
- 指标族：ascend 18 个，ubnet 9 个，名字与设计稿 §10 一致。
- 稳定后序列数：`device_count` 1、`health_code` 8、`temperature_celsius` 8、`hbm_ecc_errors` 32、`hbm_isolated_pages` 16、四个 `*_utilization_percent` 各 8、`last_success_timestamp_seconds` 5、`collection_success` 5；`port_up` 136、`port_speed_gbps` 136、`port_lane_width` 136、`port_counter` 7072（136×52）、`hrn5_up` 8、`hrn5_rate_gbps` 8、`nic_counter` 1368（8×171）、`collection_success` 6、`last_success_timestamp_seconds` 6。
- 第二轮（慢路径轮之间）`port_speed_gbps` / `port_lane_width` 仍是 136 条：speed/lane 缓存生效，序列不再在两次慢路径之间消失。
- `collection_success`：ascend 5 个源、ubnet 6 个源（`sysfs,ports,counters,link,speed,nic`）全部为 1。
- snapshot：`issues` 为 null；8 卡 utilization 四项均读到（空闲节点值为 0）；136 口每口 52 个计数；8 个 hrn5 每口 171 个计数、`rate_gbps` 400。
- 生产配置 `/var/sichek/config/*.yaml` 的 md5 启动前后均为 `df9a78b3fcd81eaf28cd8b6851312d50`。

## 现场发现

1. **第一次 daemon 启动漏了 `--setenv=SICHEK_CONFIG_DIR`，污染了生产配置目录。** 只传显式 `-c` / `-s` 并不能避免写入：`EnsureCfgFile` / `EnsureSpecFile` 的目标路径固定是 `/var/sichek/config/default_{user_config,spec}.yaml`，测试配置覆盖了生产 `default_user_config.yaml`，并新增了 `default_spec.yaml`。已用内容相同的 `ascend_user_config.yaml` 恢复（md5 核对一致）并删除 `default_spec.yaml`。只有把 `SICHEK_CONFIG_DIR` 写进 systemd 单元的命令行（`--setenv=` 或 `sh -c 'ENV=… cmd'`）才能隔离。
2. **hrn5 网卡的错误类计数子集是每口 171 个**（`ethtool -S` 全表 460 个，解析时按名字子串过滤后剩下 171 个）。设计稿 §2.3 在 `ens0f0` 上只记录了"过滤后错误类全为 0"，没有记个数，以本节实测为准。健康节点上这 171 个全为 0，`ub_nic` 判定的 13 个字段每个口都有。
3. **snapshot.json 从 128 KB 涨到 707 KB**（136 口 × 52 个端口计数 + 8 口 × 171 个网卡计数）。端口计数不裁剪是刻意的（设计稿 §10 的"20+6"是子集），但体积值得在推广前确认。
4. 端口计数里 `crc_error_sum` 在 9 个口非零（绝对值，健康节点既有）；`ub_errors` 判增量，所以不告警，与设计稿基线一致。

## 本轮未验证

- 没有注入硬件故障。失败路径（掉卡、端口枚举失败、计数增长、采集失败）靠单测覆盖，本轮未在节点上触发。
- 节点没有 `/etc/kubernetes/kubelet.conf`，K8s annotation 未验证。
- 没有做长时间 soak，只观察了两轮。
- 本轮在 `9febcb0` 上验收；此后到 `1f6e00e` 还有改动，见下一节。

---

# 最终复验（2026-12-24，commit `7d32759`）

`9febcb0` 之后又有两处行为改动：`dc32ab0`（`speed` 采集源改为全失败才失败、`Update()` 补 `ApplyDefaults`）、`7d32759`（`formatSummary` 把未知速率计为不 OK、测试重复运行安全）。（`a05b865` 的 spec 版本体校验与告警去重早于 `9febcb0`，已包含在上一节验收里。）在 `7d32759` 上重新交叉编译并复跑，节点同上一节。

构建：arm64，md5 `8521364a8c8e86a9cf8271a210dc872a`（上一轮 `da554555709845a7bbdffd2e45401d36`；二进制 md5 随构建路径变，不能作为版本指纹）。

- one-shot `ascend`：PASS，rc=0，10 s，8/8 卡 8 个 checker 全 PASS。
- one-shot `ubnet`（内置默认 spec 与显式 spec 各跑一次）：PASS，rc=0，20 / 21 s，136/136 口 UP、136/136 ≥400 Gbps、hrn5 8/8 ACTIVE。
- 隔离 daemon（`systemd-run --setenv=SICHEK_CONFIG_DIR=/tmp/sichek-test2/cfg`，`-p 19191`）：两轮无 warning / error / panic。
  - 指标族与序列数与上一节一致：ascend 18 族、ubnet 9 族；`port_counter` 7072、`nic_counter` 1368、`speed`/`lane` 136 且第二轮仍在（缓存生效）；`collection_success` ascend 5 源 + ubnet 6 源全为 1。
  - 这次节点上有负载在跑，`utilization` 读到了真实值（device 0：aic 87 / aiv 86 / aicore 100 / npu 100），功耗约 780 W、HBM 用量约 83 GB —— 上一轮空闲时四项都是 0，说明不是恒 0 的占位值。
  - 生产配置 md5 与目录清单启动前后一致（`df9a78b3…`，3 个文件）。
- 测试单元已停，`sichek-ascend` 仍在 19091 上运行。

---

# 终审修复后复验（2026-12-24，commit `1f6e00e`）

整条分支的最终整体审查又发现了几处，修在 `88a7663` + `1f6e00e`（DCMI 句柄改为引用计数共享、`NewComponent` 失败后二次调用不再返回 typed-nil、`ubnet` 端口速率跨慢路径回填、`device_lost` 改回 Critical、`ub_lost` 不再把采集失败报成 `UBDeviceLost`、部分失败记 `partial`/`partial_errors`、只读项 `driver_health` 与 `hccn_tool -g -version`、`boot` 测试、死代码删除）。在 `1f6e00e` 上重新交叉编译并复跑。

构建：arm64，GLIBC_2.34 上限。

- one-shot `ascend`：PASS，rc=0，10 s，8/8 卡 9 个 checker 全 PASS。
- one-shot `ubnet`：PASS，rc=0，24 s，136/136 口 UP、8 个 checker 全 PASS。
- `sichek ascend -s <device_count: 9 的 spec>`：`NPUDeviceLost CRITICAL device=node expected 9 devices, found 8`，`ascend: FAIL`，rc=255。**这是对上一节 FATAL 的更正**：设计稿 §6.1 写的是 Critical，§13 把"`device_lost` Critical vs 掉卡码 Fatal"列为未决项；本次改回 Critical，未擅自统一两者，待负责人拍板。
- `-i software,hbm_ecc`：输出 6 个 checker，生效。
- 隔离 daemon（`--setenv=SICHEK_CONFIG_DIR=/tmp/sichek-test3/cfg`，`-p 19191`，显式 `-s`）：两轮无 warning / error / panic。
  - 指标族与序列数不变：ascend 18 族（`health_code`/`fault_code_count` 各 8、`hbm_isolated_pages` 16、`npu_utilization_percent` 8、`collection_success`/`last_success_timestamp_seconds` 各 5），ubnet 9 族（`port_up`/`port_speed_gbps`/`port_lane_width` 各 136、`port_counter` 7072、`hrn5_up` 8、`hrn5_rate_gbps` 8、`nic_counter` 1368、`collection_success`/`last_success_timestamp_seconds` 各 6）；`collection_success` 11 个源全为 1。
  - snapshot 新增字段读到真实值：`ascend.driver_health = 0`，`ubnet.network_driver_version = 25.1.rc3.2`、`network_firmware_version = B2610_1816`；`collection` 各源 `partial` 缺省（无部分失败）。
  - 136 口 `speed_gbps` 400、`width` 4；`port_counter` 每口 52、`nic_counter` 每口 171。
- 生产配置 `/var/sichek/config/*.yaml` md5 与目录清单启动前后一致（`df9a78b3…`，3 个文件），测试单元已停，`sichek-ascend` 仍在 19091。
