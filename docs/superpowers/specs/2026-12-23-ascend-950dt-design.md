# sichek 昇腾 950DT 节点巡检设计与实施规划

> 已被 `2026-12-24-ascend-ubnet-design.md` 取代：组件拆为 `ascend` + `ubnet`，DCMI 改为进程内采集，第一版范围 P0 + P1。本文保留作历史记录。

评审稿 · 2026-12-23 · 代码基线 `main@ef20e61` · 首个目标机型 Ascend950DT，驱动 `25.1.rc3.2`。

## 1. 第一个交付物

运维人员在一台计算节点执行 `sichek ascend`，可以回答四个问题：预期的卡是否到齐、哪张卡报了什么故障、HBM 是否出现新的 ECC 错误、哪些主机端口掉线或降速。同一份采集结果供 `all`、daemon、Prometheus 和节点检查结果使用。首轮交付的范围是单机 CLI 和单节点 daemon 试点，集群推广单独验收。

## 2. 已验证的数据源

通过控制节点抽查了一台 Huawei Cloud EulerOS 3.0 ARM64 计算节点。Kubernetes 有 56 台节点各上报 8 个 `huawei.com/ascend-1980` 和 8 个 `huawei.com/ub_rdma`。型号标签为 `node.kubernetes.io/npu.chip.name=Ascend950DT`。以下硬件结果来自同一台样本，适用范围为该机型和驱动。

| 数据 | 读取路径 | 样本结果与解释 |
|---|---|---|
| 枚举、健康、芯片温度 | `libdcmi.so` 的 `dcmiv2_init`、`dcmiv2_get_device_list`、`dcmiv2_get_device_health`、`dcmiv2_get_device_temperature` | 8 个逻辑设备，ID 0–7。逐卡健康值均为 0，同轮温度 48–52 °C。旧入口 `dcmi_init` 在这版驱动返回 -8255。 |
| 当前故障码 | `dcmiv2_get_device_error_code_list` | 8 卡均成功返回空列表。实现须返回有效长度内的全部代码；非空、多码及清除路径用样本测试。 |
| HBM ECC | `dcmiv2_get_device_ecc_info`，类型 `DCMI_DEVICE_TYPE_HBM` | 8 卡 ECC 均启用。当前单／多比特、生命周期累计单／多比特、单／多比特隔离页均可读取，样本全为 0。 |
| 功耗、HBM、利用率 | `dcmiv2_get_device_power_info`、`dcmiv2_get_device_hbm_info`、`dcmiv2_get_device_utilization_rate` | 0 号卡原值 3873，对照为 387.3 W。HBM 总量 98304、已用 4896，与 CLI 的 MB 栏一致；HBM 温度 40 °C。AI Core 使用上游定义的类型 2，空闲时返回 0%，带作业时的非零值留到试点验收。 |
| 主机端口与芯片拓扑 | `/sys/class/infiniband/hrn5_*/ports/*/{state,rate}`；拓扑用 `npu-smi info -t topo` 对照 | 8 个主机端口均 ACTIVE、400 Gb/s，链路层显示 Ethernet；NPU 间拓扑显示 UB。主机端口状态不能证明每条芯片间链路都健康。样本端口没有标准 IB counters 目录。 |

## 3. 组件和采集路径

采用 DCMI v2 直接采集。官方 NPU Exporter 提供字段语义和真机对照；用其 HTTP 指标作为主输入会给单机 CLI 引入常驻服务依赖。解析 `npu-smi` 表格适合现场核验，但表格会随驱动和语言变化。首版使用可报告错误的单一采集路径。

| 接入点 | 设计 |
|---|---|
| `components/ascend/collector/` | Linux 运行时动态加载驱动库，只解析只读接口符号。先枚举真实逻辑 ID，再逐卡采集；枚举返回的数量、数组边界和重复 ID 均需校验。主机端口独立从 sysfs 采集。库缺失、单个可选符号缺失和设备查询失败分别记录。 |
| `components/ascend/` | 实现现有 `common.Component`。每轮生成一份带采样时间的快照，包含枚举结果、每卡字段有效性、错误原因和主机端口。checker、CLI、metrics 都消费这一轮结果。 |
| `cmd/command/command.go`、`cmd/command/component/`、`consts/consts.go` | 注册 `sichek ascend` 和共享组件工厂；`all -E ascend` 与 daemon 显式选择走同一工厂。试点配置通过 `ascend.enabled` 加入配置驱动的检查。普通 NVIDIA 和 CPU 节点默认不探测 DCMI。 |
| `components/ascend/checker/`、`config/` | 用户配置管理启停、周期、超时及指标开关。机型 spec 管理预期卡数、端口集合和最低速率。严格缺卡检查使用配置基线，不用当次枚举结果充当基线。 |
| `components/ascend/metrics/` | 复用现有 daemon 的 `/metrics` 端点和公共 checker 导出。采集值使用独立的 `sichek_ascend_` 前缀。 |

**超时与恢复。** 建议把 DCMI 读取放在同一二进制的内部采集子进程中。单次初始化后读全卡，父进程控制整轮期限，收集结果后再发布。Go context 本身无法中断已进入驱动的阻塞 C 调用；超时后父进程终止子进程并跟踪退出。上一进程未回收时跳过新的 DCMI 调用，避免故障节点持续堆积进程。主机端口采集独立完成。试点初值建议采集周期 30 秒、DCMI 超时 10 秒，依据单机延迟调整。

**设备身份。** 首版逐卡输出和标签采用节点内 `device`（DCMI 逻辑 ID）。物理芯片 ID、槽位用于诊断和后续关联；样本 BDF 显示 NA。Kubernetes 分配 ID 到物理芯片的对应关系必须在有作业的节点上验证。跨重启计算增量时，若无法确认还是同一物理设备，则重新建立基线。

## 4. 检查结果和指标契约

以下是拟新增的指标。表中省略前缀 `sichek_ascend_`，所有序列含 `node`。主机端口按 `port`（如 `hrn5_0/1`）标识；逐卡指标按 `device` 标识。

| 指标 | 值和用途 |
|---|---|
| `device_count`、`device_count_expected` | 成功枚举的设备数、spec 中的预期数。枚举成功且少于基线才报缺卡；枚举失败单独报采集异常。 |
| `health_code`、`fault_code_count` | 保存厂商原始健康值和当前故障码数量。健康值 0 为样本已确认的健康状态；非零保留原值，未知值显示为未知等级。具体十六进制故障码列表写入 CLI 和 checker 详情。 |
| `temperature_celsius`、`power_watts`、`aicore_utilization_percent` | 芯片温度、实际功耗、AI Core 利用率。功耗原值乘以 0.1。首轮温度和功耗做观测，温度告警阈值须有对应机型依据。 |
| `hbm_total_bytes`、`hbm_used_bytes`、`hbm_temperature_celsius` | HBM 容量、用量、温度。ARM64 验收以样本容量 98304 MiB 对齐 96 GiB；带作业时复核已用量。 |
| `hbm_ecc_enabled`、`hbm_ecc_errors{scope,kind}`、`hbm_isolated_pages{kind}` | `scope=current/lifetime`，`kind=single_bit/multi_bit`。保留硬件读数，进程重启或设备重置后仍能解释。首个有效样本建立基线；后续同设备累计多比特错误增长触发异常，单比特增长先记录。计数下降或跨设备跳变时重建基线。 |
| `port_up`、`port_speed_gbps` | 读取到明确的活动或非活动状态时输出 1 或 0，速率按 Gb/s。分别报告预期端口缺失、已知掉线、活动端口低于基线。读取失败报告未知。 |
| `collection_success{source}`、`last_success_timestamp_seconds{source}` | `source` 使用有限集合，如 `inventory`、`health`、`fault`、`ecc`、`ports`、`telemetry`。当轮某组只成功读取部分设备，该组成功值为 0，CLI 指出失败的设备和字段。时间戳记录该组最近一次全部读取成功的时间。 |

每轮替换本组件的遥测序列集合，清理消失设备、端口和本轮失效的字段；真实零值正常发布。字段缺失不得沿用上一轮正常值。硬件异常和采集异常分别生成 checker 结果，复用现有“异常值为 1、恢复后清除”的约定。CLI 显式请求本组件，若核心检查无法完成，应在汇总中给出原因和失败退出状态。

**NVIDIA 对照原则。** 两边可以复用缺卡、温度、功耗、容量和链路降速的运维判断。ECC 保留统计周期，AI Core 利用率保留计算单元含义。950DT 的互联采用 UB 语义，故障依据 DCMI 健康状态和厂商故障码。CRC、重传、芯片间链路和 HCCL 性能分别需要自己的数据源和验收用例。

## 5. 实施顺序与验收

| 里程碑 | 交付与验收条件 |
|---|---|
| M1 单机 CLI | 完成 collector、checker、配置、命令注册与 ARM64 构建。用成功、空集、部分失败、超时驱动样本跑表驱动测试。在 950DT 上运行 `sichek ascend`，同一时段比对 `npu-smi info -m`、`-t health`、`-t ecc`、`-t current-fault-event` 和 sysfs。应显示 8 卡、8 端口和逐项可解释的结果。 |
| M2 daemon 与上报 | 注册到 `all` 和 daemon，接指标与节点检查结果。对同一测试快照断言 CLI、checker 和 Prometheus 值一致。连续输入 8→7→8 卡、端口 400→降速→恢复、故障码多条→清除，验证告警恢复和陈旧序列删除；故障注入使用测试样本。执行 `go test ./components/ascend/... ./cmd/command/... ./metrics/... ./service/...` 及全量 `go test ./...`，另在无驱动环境验证通用命令照常启动。 |
| M3 单节点容器试点 | 增加 ARM64 构建目标、匹配运行库的镜像和昇腾 Helm 配置。使用管理员选定的单节点试点标签与 950DT 型号标签，显式指定配置／spec 来源，避免 IP 节点名推导错误。验证 DCMI 库、驱动依赖和设备文件访问；巡检 Pod 不申请 NPU 调度配额。核对 8 卡可见性、`/metrics`、节点 annotation、采集耗时及试点前后可分配资源。移除试点 release 后，验证节点资源和设备插件健康。 |
| M4 扩展 | 在有任务的节点验证 AI Core 利用率非零值，以及 PodResources 设备 ID 与芯片的对应关系；验证 UB CRC、重传计数的端口映射、单位及重启语义。用这些结果决定是否接入作业归属与芯片间链路告警，再扩大节点范围。 |

试点 spec 建议预期 8 个设备、主机端口 `hrn5_0/1` 至 `hrn5_7/1`、活动速率至少 400 Gb/s。这组值属于本次样本机型。首个开发目标为 **M1**，首个部署目标为 **M3 的一台计算节点**。

## 依据

- sichek 的现有入口和结果契约见 [组件工厂](../../../cmd/command/component/all.go)、[组件选择与汇总](../../../cmd/command/component/common.go)、[daemon](../../../cmd/command/daemon/run.go)、[checker 指标](../../../metrics/prometheus.go)。
- 昇腾接口和指标参考固定版本 [A950Manager](https://github.com/Ascend/mind-cluster/blob/v26.2.1/component/ascend-common/devmanager/a950mgr.go)、[DCMI v2](https://github.com/Ascend/mind-cluster/blob/v26.2.1/component/ascend-common/devmanager/dcmi/dcmi_v2.go)、[官方 Prometheus 指标表](https://github.com/Ascend/mind-cluster/blob/v26.2.1/docs/zh/scheduling/06_api/00_npu_exporter/01_prometheus_metrics_api.md)。
