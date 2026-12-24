# Ascend 950DT UB 网络巡检 Implementation Plan

> **状态（2026-12-24）**：本计划已实现并落在本分支；评审与修复后的真机复验见 `docs/reports/2026-12-24-ascend-ubnet-field-regression.md`，设计与实测基线见 `docs/superpowers/specs/2026-12-24-ascend-ubnet-design.md`。下文保留为历史计划，复选框未回填；实际文件划分与计划略有出入（ascend checker 按一 checker 一文件拆分、未单独建 `runner.go` / `delta.go` / `check_link.go`），以代码为准。

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox syntax for tracking.

**Goal:** 在 Ascend950DT 节点增加 ascend 和 ubnet 两个组件，用 DCMI v2、hccn_tool、sysfs 和 ethtool 采集 NPU 健康及 UB 网络状态，并接入 CLI、daemon、Prometheus、snapshot 和 Kubernetes annotation。

**Architecture:** pkg/ascend 提供可 mock 的 DCMI v2、hccn_tool、sysfs 和 ethtool 边界。两个组件只消费结构化快照，分别负责健康检查、指标导出、缓存和 CLI 展示。DCMI 在进程内动态加载且只调用 dcmiv2_*，每张卡一个 goroutine，组件用 in-flight 守卫防止重入。两个组件保持默认关闭，通过 user config 的 enable: true 或 -E ascend,ubnet 启用。

**Tech Stack:** Go 1.23、CGo dlopen/dlsym、CANN DCMI v2 ABI、Cobra、Prometheus client、YAML、Testify、Go embed。

---

## 文件结构和责任边界

| 单元 | 文件 | 责任 |
|---|---|---|
| DCMI ABI | pkg/ascend/dcmi/include/dcmi_v2_abi.h、pkg/ascend/dcmi/*.go | 节点版结构体布局、动态库加载、符号解析、错误码转换、真实实现和 mock |
| hccn | pkg/ascend/hccn/*.go | 进程组超时、并发上限、dev_info、speed、version 输出解析 |
| sysfs/ethtool | pkg/ascend/sysfs/*.go、pkg/ascend/ethtool/*.go | hrn5 端口、davinci 设备、netdev 状态、ethtool 错误计数 |
| fault code | pkg/ascend/faultcode/faultCode.json、*.go | 821 个码的 embed、十六进制解析、level 映射和 spec override |
| Ascend 组件 | components/ascend/{collector,checker,config,metrics}/*.go、ascend.go | DCMI 快照、NPU checker、配置、指标和 Component |
| UBNet 组件 | components/ubnet/{collector,checker,config,metrics}/*.go、ubnet.go | UB 快慢路径、增量基线、UB/NIC checker、配置、指标和 Component |
| CLI/服务接入 | cmd/command/component/{ascend,ubnet}.go、cmd/command/{command.go,component/all.go}、service/info.go、consts/consts.go | 命令、工厂、默认关闭、annotation 和 checker ID |
| 测试工具 | pkg/ascend/testdata、components/{ascend,ubnet}/testdata | DCMI 动态库桩、hccn 脚本桩、sysfs fixture、快照 fixture |

---

### Task 1: 建立组件常量、配置和硬件 spec

**Files:**
- Modify: consts/consts.go
- Modify: pkg/utils/linux.go
- Create: components/ascend/config/config.go
- Create: components/ascend/config/spec.go
- Create: components/ascend/config/default_spec.yaml
- Create: components/ubnet/config/config.go
- Create: components/ubnet/config/spec.go
- Create: components/ubnet/config/default_spec.yaml
- Test: components/ascend/config/spec_test.go
- Test: components/ubnet/config/spec_test.go
- Test: pkg/utils/linux_test.go

- [ ] **Step 1: 写失败测试，固定默认关闭和 spec 回退行为**

~~~go
func TestLookupSpecUsesChipNameThenDefault(t *testing.T) {
    specs := []byte("ascend:\n  Ascend950DT:\n    device_count: 8\n  default:\n    device_count: 1\n")
    got, err := LoadSpecs(bytes.NewReader(specs), "Ascend950DT")
    require.NoError(t, err)
    require.Equal(t, 8, got.Ascend.DeviceCount)

    fallback, err := LoadSpecs(bytes.NewReader(specs), "Unknown")
    require.NoError(t, err)
    require.Equal(t, 1, fallback.Ascend.DeviceCount)
}
~~~

- [ ] **Step 2: 运行测试确认接口尚未实现**

Run: go test ./components/ascend/config ./components/ubnet/config ./pkg/utils

Expected: FAIL because the new config loaders and IsAscendNPUExist are undefined.

- [ ] **Step 3: 添加常量和配置类型**

在 consts/consts.go 添加组件 ID 19、20，checker ID 4601–4608、4701–4707，以及 UbnetCmdTimeout = 60 * time.Second。不要把 ascend 或 ubnet 加入 DefaultComponents。

- [ ] **Step 4: 实现配置和 spec 加载**

两个配置类型都提供 GetQueryInterval、GetCacheSize、GetEnableMetrics。缺少配置段时返回内置默认值。提供 LoadSpecs(io.Reader, chipName) 和 LookupSpec(path, chipName)，先查 chip name，再查 default。Ascend spec 包含设备数、版本要求、可选温度／功耗／电压阈值、ECC 增量阈值和 fault_code_overrides。UBNet spec 包含 hrn5 数量、每卡可用端口数、最低速率、NIC 驱动、PFC 开关和错误临界增量。

- [ ] **Step 5: 实现设备存在探测**

IsAscendNPUExist 检查 /dev/davinci0 和 /sys/class/devdrv-class/davinci0，允许测试用环境变量替换根目录。不存在时返回 false，不执行 DCMI 初始化。

- [ ] **Step 6: 运行配置测试并提交**

Run: gofmt -w consts/consts.go pkg/utils/linux.go components/ascend/config components/ubnet/config && go test ./components/ascend/config ./components/ubnet/config ./pkg/utils

Expected: PASS.

Commit: git add consts pkg/utils components/ascend/config components/ubnet/config && git commit -m "feat(ascend): add component configuration contracts"

---

### Task 2: 实现 DCMI v2 动态绑定和 ABI 断言

**Files:**
- Create: pkg/ascend/dcmi/include/dcmi_v2_abi.h
- Create: pkg/ascend/dcmi/dcmi.go
- Create: pkg/ascend/dcmi/dcmi_cgo.go
- Create: pkg/ascend/dcmi/dcmi_mock.go
- Test: pkg/ascend/dcmi/dcmi_test.go
- Test: pkg/ascend/dcmi/abi_test.go

- [ ] **Step 1: 写 ABI 和错误映射测试**

测试覆盖 -8001、-8009、-8012、-8255、缺少符号、库文件不存在和初始化失败。ABI 测试固定 dcmi_port_pkt_stats_info 为 520 B、dcmi_ecc_info 为 28 B、dcmi_hbm_info 为 32 B。源码断言不得出现 v1 符号名 dcmi_init 或 dcmi_get_。

- [ ] **Step 2: 定义节点版最小 ABI**

dcmi_v2_abi.h 只声明设计中的 12 个结构体、5 个枚举、错误码和实际使用的 dcmiv2_* 原型，包含 DCMI_SYSTEM_START_FINISH = 16。用 C11 _Static_assert 固定结构体大小和关键偏移，包括 crc_error_sum@320、core_mib_rxpfcpkts@344、rxdma_icrc_err_cnt_queue_0@392、reserved@424。不要复制 CANN 头文件的注释和许可文本。

- [ ] **Step 3: 实现动态库解析**

dcmi.Interface 至少提供 Init、DeviceList、Health、ErrorCodes、ErrorInfo、FaultEvents、Temperature、Power、Voltage、HBM、ECC、MultiUtil、BootStatus、BoardInfo、ChipInfo、ELabel、MainBoardID、DieID、ComponentVersion、PortList、PortPktStats、DriverHealth、Versions 和 DriverLibPath。使用 dlopen(RTLD_LAZY|RTLD_GLOBAL) 与 dlsym。路径顺序为 SICHEK_ASCEND_DCMI_PATH、ldconfig -p、/usr/local/Ascend/driver/lib64/driver/libdcmi.so。每个符号缺失只标记对应能力为 unsupported。

- [ ] **Step 4: 加入进程内 in-flight 守卫**

DCMI collector 只允许一轮采集运行。上一轮未完成时返回上一份快照并设 Stale=true。连续超过三个 query interval 时由 checker 报 NPUCollectionFailed。用 mutex 保护 inFlight、last 和 lastSuccess。

- [ ] **Step 5: 实现 mock 并运行测试**

mock 支持 8 卡、0 卡、设备列表成功但 sysfs 缺卡、-8012、多个故障码、ECC 增长和缺符号场景。

Run: CGO_ENABLED=1 go test ./pkg/ascend/dcmi -v

Expected: PASS，且测试输出不含 v1 符号调用。

- [ ] **Step 6: 验证两种目标架构的 ABI 编译**

Run: GOOS=linux GOARCH=amd64 CGO_ENABLED=1 go test ./pkg/ascend/dcmi
Run: GOOS=linux GOARCH=arm64 CGO_ENABLED=1 CC=aarch64-linux-gnu-gcc go test ./pkg/ascend/dcmi

Expected: ABI assertions compile on both targets. Runtime arm64 deployment is outside this phase.

- [ ] **Step 7: 提交**

Commit: git add pkg/ascend/dcmi && git commit -m "feat(ascend): bind node DCMI v2 ABI"

---

### Task 3: 实现 hccn_tool、sysfs 和 ethtool 适配层

**Files:**
- Create: pkg/ascend/hccn/hccn.go
- Create: pkg/ascend/hccn/runner.go
- Create: pkg/ascend/hccn/parser.go
- Create: pkg/ascend/hccn/hccn_test.go
- Create: pkg/ascend/sysfs/sysfs.go
- Create: pkg/ascend/sysfs/sysfs_test.go
- Create: pkg/ascend/ethtool/ethtool.go
- Create: pkg/ascend/ethtool/ethtool_test.go

- [ ] **Step 1: 写 hccn parser 测试**

固定输出测试 dev_info 首表解析，忽略后续 IP/EID 表。测试 speed 的 400 G、X4、normal。Other_Error、Invalid input 和 Unsupported operation 都必须返回错误，不做字符串猜测重试。

- [ ] **Step 2: 实现 Runner 和进程组取消**

定义 Runner 接口，包含 DevInfo(context.Context, int)、Speed(context.Context, int, int, int) 和 Version(context.Context, int)。命令路径使用 SICHEK_ASCEND_HCCN_PATH，默认 /usr/local/Ascend/driver/tools/hccn_tool，最后允许 /usr/bin/hccn_tool。每次命令使用 Setpgid、Cancel 杀进程组和 WaitDelay，超时默认 5 秒。Speed 使用全局信号量，默认上限 32。

- [ ] **Step 3: 实现 sysfs 适配**

枚举 /sys/class/infiniband/hrn5_*，读取 state、phys_state、rate、link_layer、gid_attrs/ndevs/0 和 node_guid。只处理 hrn5 映射出的 8 个 netdev，排除 ipourma* 和 bond slave。设备探测读取 /sys/class/devdrv-class/davinci*。

- [ ] **Step 4: 实现 ethtool 错误类解析**

执行 ethtool -S，保留名称含 crc、err、drop、pause、pfc、discard、fifo、miss、timeout、reset、flap、down 的计数器。解析失败返回错误而不是空的健康结果。

- [ ] **Step 5: 运行边界测试并提交**

Run: go test ./pkg/ascend/hccn ./pkg/ascend/sysfs ./pkg/ascend/ethtool -v

Expected: PASS, including parser errors, process timeout, hrn5 fixture filtering and ethtool counter filtering.

Commit: git add pkg/ascend/hccn pkg/ascend/sysfs pkg/ascend/ethtool && git commit -m "feat(ubnet): add hccn and host network collectors"

---

### Task 4: 实现 Ascend collector、快照和 delta 基线

**Files:**
- Create: components/ascend/collector/collector.go
- Create: components/ascend/collector/types.go
- Create: components/ascend/collector/collector_test.go
- Create: components/ascend/collector/testdata/dcmi_cases.json

- [ ] **Step 1: 定义可序列化快照**

~~~go
type Snapshot struct {
    Time          time.Time
    Stale         bool
    DeviceCount   int
    ExpectedCount int
    Devices       []DeviceSnapshot
    Collection    CollectionState
}
~~~

每个设备保存逻辑 ID、健康、故障码及描述、温度、功耗、电压、HBM、ECC、multi utilization、boot、版本、身份和字段错误。错误字段不沿用上一轮值。

- [ ] **Step 2: 实现每卡并发采集**

先初始化 DCMI、读取设备列表、版本和 driver health。每张卡一个 goroutine，读取 health、故障码、telemetry、HBM、ECC、boot、身份和版本。卡数为 0 时读取 davinci sysfs，只有 DCMI 和 sysfs 都少于 spec 才提供 device lost 证据。

- [ ] **Step 3: 实现 delta 基线**

按 device ID 保存 ECC lifetime 基线。首个样本只建基线，计数下降时重置，double-bit 或 isolated page 增长记录 critical，single-bit 按 spec 阈值记录 warning。one-shot 由组件层触发两轮采集。

- [ ] **Step 4: 写 collector 测试**

覆盖 8 卡正常、0 卡与 sysfs 交叉验证、设备列表缺卡、-8012、部分字段失败、stale、ECC 首样本、增长和计数下降。断言快照 JSON 不含 NaN、Inf 或旧设备序列。

- [ ] **Step 5: 运行测试并提交**

Run: go test ./components/ascend/collector -v

Expected: PASS.

Commit: git add components/ascend/collector && git commit -m "feat(ascend): collect NPU health snapshots"

---

### Task 5: 实现 UBNet 快慢 collector 和端口增量

**Files:**
- Create: components/ubnet/collector/collector.go
- Create: components/ubnet/collector/types.go
- Create: components/ubnet/collector/delta.go
- Create: components/ubnet/collector/collector_test.go
- Create: components/ubnet/collector/testdata/hccn_dev_info.txt
- Create: components/ubnet/collector/testdata/hccn_speed.txt

- [ ] **Step 1: 定义端口快照和采集源**

端口键固定为 device、udie、port。快照保存 DCMI port mode、link、端口包统计、hccn link、hccn speed/cap/width/status、hrn5 sysfs 和 NIC counters。过滤 port_mode != 0，不硬编码 17 个端口。

- [ ] **Step 2: 实现快路径**

按设计顺序串行阶段、并行阶段：读取 hrn5 sysfs；每卡读取 DCMI port count/list 并过滤 mode 0；每卡一个 goroutine 读取 port stats；每卡一个 goroutine 执行 hccn dev_info；并行读取 8 个 hrn5 netdev 的 ethtool counters。快路径只判明确可用的 link、错误字段和 NIC 状态。

- [ ] **Step 3: 实现慢路径缓存**

每十轮运行 hccn speed，最多 32 个并发调用，更新 speed/cap/width/status。慢路径失败保留上一份有效值，同时把 collection_success{source="speed"} 设为 0。版本查询每轮一次。

- [ ] **Step 4: 实现端口 delta**

按 device、udie、port 建基线。只对设计规定的 11 个错误字段和 4 个 PFC 字段判增量。绝对值非零但没有增长不能报错。计数下降时重建基线。drop、loopback、retry、FEC 和 ICRC 字段只上报，不参与 v1 checker。

- [ ] **Step 5: 写 collector 测试**

覆盖 18 口过滤为 17 口、mode 2 过滤、136 口并行结果合并、hccn 错误、speed 缓存、端口计数首样本／增长／下降、hrn5 缺失和 stale。使用 fake Runner 和 fake sysfs，不执行真实命令。

- [ ] **Step 6: 运行测试并提交**

Run: go test ./components/ubnet/collector -v

Expected: PASS and no test invokes a host hccn_tool.

Commit: git add components/ubnet/collector && git commit -m "feat(ubnet): collect UB and hrn5 network snapshots"

---

### Task 6: 加入故障码解析和 checker

**Files:**
- Create: pkg/ascend/faultcode/faultCode.json
- Create: pkg/ascend/faultcode/faultcode.go
- Create: pkg/ascend/faultcode/faultcode_test.go
- Create: components/ascend/checker/checker.go
- Create: components/ascend/checker/check_device.go
- Create: components/ascend/checker/check_fault.go
- Create: components/ascend/checker/check_collect.go
- Create: components/ascend/checker/checker_test.go
- Create: components/ubnet/checker/checker.go
- Create: components/ubnet/checker/check_link.go
- Create: components/ubnet/checker/check_errors.go
- Create: components/ubnet/checker/check_collect.go
- Create: components/ubnet/checker/checker_test.go

- [ ] **Step 1: embed and test the fault table**

将设计指定 sha256 为 80c5f2e964be372009f397420017d2cc9ed5b03a910ae61e795b53f5ad8993e5 的 faultCode.json 放入 embed。支持 9 位码。映射为 SeparateNPU/PreSeparateNPU→critical，RestartNPU/RestartBusiness/RestartRequest→fatal，FreeRestartNPU→critical，SubHealth→warning，NotHandle→info，unknown→critical。overrides 先于内置表。测试 821 个码、未知码、0x200001002 与 0x020001002。

- [ ] **Step 2: 实现 Ascend checker**

注册 device_lost、fault_code、temperature、power_voltage、hbm_ecc、software、boot、collect 八个 checker。device lost 只有 DCMI 和 davinci sysfs 都低于 spec 才报 Critical。health 0/1/2/3 提供 info/warning/critical 下限，-8012 转为 0x40F84E00，错误码取最高 level。boot 允许 3 和 16。软件版本使用数字前缀和 dev < alpha < beta < rc < release，不调用 common.CompareVersion。

- [ ] **Step 3: 实现 UBNet checker**

注册 ub_lost、ub_link、ub_speed、ub_errors、ub_pfc、ub_nic、collect 七个 checker。hrn5 数量或每卡可用口数不符报 Critical。dev_info down 口按 1 个 Warning、2 个或全部 Critical。speed 不正常或低于 400 Gbps 报 Critical，width 小于 cap 报 Warning。11 个错误字段按增量 Warning／spec 阈值 Critical，4 个 PFC 字段按增量 Warning。NIC 状态和 ethtool 增量按设计判定。

- [ ] **Step 4: 写 checker 表驱动测试**

断言 CheckerResult 的 Name、ErrorName、Device、Detail、Level 和 Status。覆盖 info 级 NotHandle 不产生 issue、掉卡信号与 fault code 信号各自保留、down 口数量分级、端口增量、PFC 关闭和 unknown netdev operstate 不判故障。

- [ ] **Step 5: 运行测试并提交**

Run: go test ./pkg/ascend/faultcode ./components/ascend/checker ./components/ubnet/checker -v

Expected: PASS.

Commit: git add pkg/ascend/faultcode components/ascend/checker components/ubnet/checker && git commit -m "feat(ascend): add NPU and UB health checkers"

---

### Task 7: 实现 metrics、snapshot 和 Component 运行骨架

**Files:**
- Create: components/ascend/metrics/metrics.go
- Create: components/ubnet/metrics/metrics.go
- Create: components/ascend/ascend.go
- Create: components/ubnet/ubnet.go
- Create: components/ascend/ascend_test.go
- Create: components/ubnet/ubnet_test.go

- [ ] **Step 1: 实现 Ascend metrics**

创建 sichek_ascend_ 指标：device_count、device_count_expected、逐卡 health/fault/temperature/power/voltage、HBM、ECC（scope/kind）、四类 utilization、collection success 和 timestamp。每轮先 reset，再只写本轮读到的设备和字段，写入前做 finite guard。

- [ ] **Step 2: 实现 UBNet metrics**

创建 sichek_ubnet_ 指标：逐端口 link/speed/width、port_counter、hrn5 状态、NIC counter、collection success 和 timestamp。counter 名称来自固定白名单，不能直接把命令输出字段作为任意标签。

- [ ] **Step 3: 实现 Component 结构**

两个 Component 仿照 components/cpu/cpu.go，使用 sync.Once、common.CommonService、缓存环和 common.Check。组件缺少 config 段时使用内置默认值，不创建 EventFilter。HealthCheck 调 collector、导出 metrics、运行 checker、写入缓存。PrintInfo 对 Status=abnormal 且 Level=info 返回通过。

- [ ] **Step 4: 接入 snapshot**

使 LastInfo 返回可 JSON 序列化的 collector snapshot，service snapshot 记录 components["ascend"] 和 components["ubnet"]。annotation issues 继续由统一 service 处理。测试 finite guard 和消失设备清理。

- [ ] **Step 5: 运行组件测试并提交**

Run: go test ./components/ascend/... ./components/ubnet/... ./metrics ./service

Expected: PASS.

Commit: git add components/ascend components/ubnet && git commit -m "feat(ascend): add component metrics and snapshots"

---

### Task 8: 接入 CLI、all、daemon 和 annotation

**Files:**
- Create: cmd/command/component/ascend.go
- Create: cmd/command/component/ubnet.go
- Modify: cmd/command/command.go
- Modify: cmd/command/component/all.go
- Modify: service/info.go
- Test: cmd/command/component/ascend_test.go
- Test: cmd/command/component/ubnet_test.go
- Test: cmd/command/component/all_test.go
- Test: service/info_test.go

- [ ] **Step 1: 添加 CLI 命令**

仿 cmd/command/component/cpu.go 添加 sichek ascend 和 sichek ubnet，支持 -c、-s、-v、-i。UBNet 不新增别名。root command 注册两个命令，命令需要 root 权限。

- [ ] **Step 2: 添加组件工厂门控**

在 cmd/command/component/all.go 的 NewComponent 添加两个 case。门控使用 IsAscendNPUExist，失败时返回清晰的 bypass 错误。不要修改 all/daemon 循环，不把组件加入 DefaultComponents，因此 NVIDIA 节点默认行为不变。

- [ ] **Step 3: 接入 annotation**

在 service/info.go 的 nodeAnnotation、getAnnotationsByItem 和 setAnnotationsByItem 增加 ascend 和 ubnet case。

- [ ] **Step 4: 写 CLI 和 annotation 测试**

断言命令名称、flag、工厂返回组件、无 Ascend 设备时 bypass、info level 不使 CLI FAIL、annotation 能保存并恢复两个组件的 issues。

- [ ] **Step 5: 运行命令接入测试并提交**

Run: go test ./cmd/command/... ./service/... && go run ./cmd --help | grep -E 'ascend|ubnet'

Expected: 两个命令出现在 help 中，测试 PASS。

Commit: git add cmd/command service/info.go && git commit -m "feat(ascend): register ascend and ubnet commands"

---

### Task 9: 完善构建和打包验证

**Files:**
- Modify: .goreleaser.yaml
- Modify: Makefile
- Test: scripts/test-ascend-build.sh

- [ ] **Step 1: 验证 embed 和 CGo 在当前 amd64 构建**

Run: CGO_ENABLED=1 GOOS=linux GOARCH=amd64 go test ./pkg/ascend/... ./components/ascend/... ./components/ubnet/...

Expected: PASS.

- [ ] **Step 2: 添加 ARM64 ABI 编译检查**

增加 ascend-abi-arm64 目标，只编译 pkg/ascend/dcmi 的 ABI 断言。不要声称已经交付 ARM64 deb 或镜像，完整 ARM64 产物留给部署阶段。

- [ ] **Step 3: 确认打包包含 embed 内容**

Run: go build -mod=vendor -o /tmp/sichek-ascend ./cmd/main.go && strings /tmp/sichek-ascend | grep -E 'faultCode|Ascend950DT'

Expected: binary contains embedded fault table and default spec identifiers.

- [ ] **Step 4: 运行全量测试并提交**

Run: go test ./...

Expected: PASS with zero failures.

Commit: git add .goreleaser.yaml Makefile scripts && git commit -m "build(ascend): verify ABI and embedded assets"

---

### Task 10: 真机验收和报告

**Files:**
- Create: docs/reports/2026-12-24-ascend-ubnet-field-regression.md
- Create: scripts/field/ascend-ubnet-check.sh

- [ ] **Step 1: 在 10.222.43.87 采集基线**

通过控制节点和 jump-host 运行 sichek ascend、sichek ubnet、npu-smi info -m、npu-smi info -t health、npu-smi info -t ecc、npu-smi info -t usages、hccn_tool -g -dev_info -i 0 和 hrn5 sysfs 读取。输出按同一时间戳保存到脱敏报告，不保存凭据和完整环境文件。

- [ ] **Step 2: 验证正常条件**

Ascend 输出 8 张卡，健康、boot、ECC 与 DCMI/npu-smi 对齐。UBNet 输出每卡 17 个 mode 0 端口，共 136 个端口，hccn link 全 UP，hrn5 全 ACTIVE，速率 400 Gb/s。单轮耗时满足 Ascend ≤0.5 s、UBNet ≤4 s。

- [ ] **Step 3: 验证故障和恢复**

优先使用 mock 快照验证 8→7→8 卡、link down→恢复、400→降速→恢复、故障码出现→清除。现场只做用户明确批准的无破坏验证。确认 checker annotation、Prometheus 和 snapshot 同时恢复，旧设备和旧端口序列被删除。

- [ ] **Step 4: 验证 daemon soak**

使用临时 config、关闭 reporter、snapshot 写入 /tmp，运行 daemon 1 小时。记录每轮耗时、stale 次数、goroutine 数、采集失败和误报，确认 in-flight 守卫不出现同卡并发 DCMI 调用。

- [ ] **Step 5: 编写报告并提交**

报告包含硬件与驱动版本、命令输出摘要、指标样例、耗时、失败项和未验证项。

Commit: git add docs/reports scripts/field && git commit -m "test(ascend): record 950DT ubnet field validation"

---

## Self-review checklist

- 设计中的 P0 已覆盖：DCMI v2、in-flight、device_lost、UB lost/link、collect checker、CLI、daemon、metrics、snapshot、annotation。
- 设计中的 P1 已覆盖：fault code、temperature、power/voltage、HBM ECC、software、boot、speed、errors、PFC、NIC、版本比较器和 override。
- 设计中的 P2 没有进入实施任务：bit_err、su_ber、serdes、link_stat 闪断、topology、URMA/EID、一致性主动探测、dmesg 规则、事件订阅、npu-exporter 透传。
- 掉卡级别固定为两个独立信号：device_lost 为 Critical，fault_code 按码表映射为 Fatal/Critical/Warning/Info。
- 旧 NVIDIA 和 Infiniband 行为没有被默认列表改变。昇腾节点需要显式禁用 Infiniband。
- 计划没有把完整 ARM64 产物伪装成已交付，只包含 ABI 交叉编译验证。
- 计划要求每轮清理消失设备和端口，避免 snapshot、Prometheus 和 annotation 保留陈旧状态。
