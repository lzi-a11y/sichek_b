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
