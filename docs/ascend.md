# Ascend 950DT Components: `ascend` and `ubnet`

Two components adapt sichek to Huawei Ascend 950DT nodes (aarch64, Huawei Cloud EulerOS 3.0, CANN/driver 25.1.rc3.2):

- **`ascend`** — the NPUs themselves, read in-process through the vendor DCMI v2 `libdcmi.so` (loaded with `dlopen`, no link-time dependency).
- **`ubnet`** — the UB (Unified Bus) ports of the NPUs plus the node's `hrn5` host NICs, read through DCMI v2, `hccn_tool`, sysfs and `ethtool -S`.

Both share `pkg/ascend` (`dcmi`, `hccn`, `sysfs`, `ethtool`, `faultcode`). The full design, measurement data and risk list are in `docs/superpowers/specs/2026-12-24-ascend-ubnet-design.md`; the field verification report is `docs/reports/2026-12-24-ascend-ubnet-field-regression.md`.

## Default OFF

Neither component is in `consts.DefaultComponents`. A node runs them only when asked explicitly:

```bash
# one-shot
sichek ascend -c /var/sichek/config/default_user_config.yaml -v
sichek ubnet  -c /var/sichek/config/default_user_config.yaml -v

# daemon / all
sichek daemon run -E ascend,ubnet -p 19091 -f /var/log/sichek-ascend.log -l info
sichek all -E ascend,ubnet
```

Or set `enable: true` under the `ascend:` / `ubnet:` section of the user config. `sichek all` and the daemon skip both components on a node without Ascend NPUs (`utils.IsAscendNPUExist()` checks `/sys/class/devdrv-class/davinci*`).

On an Ascend node the NVIDIA/IB components do not apply; leave `infiniband` out of any `-E` list. The components are compiled on linux/amd64 and linux/arm64 (cgo is required; the arm64 build needs an aarch64 C cross compiler). The C ABI header (`pkg/ascend/dcmi/include/dcmi_v2_abi.h`) is laid out to match the vendor header shipped on the 950DT node and is checked by compile-time `_Static_assert`s.

## Configuration

`ascend` (`components/ascend/config/default_spec.yaml` for the spec):

```yaml
ascend:
  enable: true                 # default false unless listed in -E
  query_interval: 30s
  cache_size: 5
  enable_metrics: true
  one_shot_delta_window: 10s   # one-shot only: second ECC sample window, see below
  ignored_checkers: []         # checker names to drop, e.g. [software]
```

`ubnet` (`components/ubnet/config/default_spec.yaml` for the spec):

```yaml
ubnet:
  enable: true
  query_interval: 30s
  slow_query_interval: 5m      # hccn_tool -g -speed cadence, ceil(slow/query_interval) rounds
  cache_size: 5
  enable_metrics: true
  one_shot_delta_window: 10s   # one-shot only: second port-counter/ethtool sample window
  hccn_timeout: 5s
  hccn_max_parallel: 32
  ignored_checkers: []
```

Hardware baselines (spec fields; `Ascend950DT` section, `default` as fallback):

| Field | `ascend` | `ubnet` |
|---|---|---|
| counts | `device_count: 8` | `hrn5_count: 8`, `ports_per_device: 17` |
| versions | `driver_version: ">=25.1.rc3.2"`, `firmware_version: ">=9.2.0.105.200"` | — |
| thresholds | `temperature.{warning_c,critical_c}`, `power.max_w`, `voltage.{min_v,max_v}` — all optional; unset means observe only | `min_speed_gbps: 400`, `ub_error_critical_delta: 0`, `check_pfc: true` |
| ECC | `hbm_ecc.single_bit_delta_per_interval` | — |
| codes | `fault_code_overrides: {"0x…": "critical"}` | — |

Only the `>=` operator (or a bare version) is accepted in version specs; any other operator or a malformed version is logged as a spec configuration error and never reported as a node problem.

## Checkers and levels

`ascend` (`components/ascend/checker`, one file per checker):

| checker | ErrorName | judges | level |
|---|---|---|---|
| `device_lost` | `NPUDeviceLost` | DCMI device count < spec **and** sysfs `davinci*` count < spec; disagreement or unreadable sysfs → `NPUCollectionFailed` | Critical |
| `fault_code` | `NPUFaultCode` | per-code lookup in the 821-code table (`faultCode.json`, from `Ascend/mind-cluster`), severity by group | by table (Fatal for Restart* groups) |
| `temperature` | `NPUTemperatureHigh` | temperature against spec thresholds | Warning / Critical |
| `power_voltage` | `NPUPowerVoltageAbnormal` | power and voltage against spec ranges | Warning |
| `hbm_ecc` | `NPUHBMECCError` | per-interval deltas: double-bit or isolated-page > 0 → Critical; single-bit above spec → Warning | Critical / Warning |
| `software` | `NPUSoftwareVersionLow` | driver and IMU firmware against spec versions | Warning |
| `boot` | `NPUBootIncomplete` | `boot_status` not in {3, 16} | Critical |
| `collect` | `NPUCollectionFailed` | DCMI library/Init failure, > 3 stale rounds, every-device failures of health/fault/hbm/ecc; lists partial read failures at Info | Critical |

An unreadable `health` that returns DCMI `-8012` (device not ready) is turned into the dropped-card fault code `0x40F84E00` and judged by `fault_code`.

`ubnet` (`components/ubnet/checker/checker.go`):

| checker | ErrorName | judges | level |
|---|---|---|---|
| `ub_lost` | `UBDeviceLost` | hrn5 count < spec; any card's mode-0 port count ≠ spec. Collection failures are reported as `UBCollectionFailed` instead | Critical |
| `ub_link` | `UBPortDown` | `-g -dev_info` Link Status: 1 down → Warning, ≥ 2 or all down → Critical; unknown status (port missing from `dev_info`) → Warning | Warning / Critical |
| `ub_speed` | `UBPortSpeedDegraded` | Speed < `min_speed_gbps` or Status ≠ normal → Critical; Width < Cap → Warning. Values are carried forward from the last slow sweep | Critical / Warning |
| `ub_errors` | `UBPortErrors` | 11 port error counters' deltas > 0 → Warning; above `ub_error_critical_delta` → Critical | Warning / Critical |
| `ub_pfc` | `UBPortPFC` | 4 PFC/pause counter deltas > 0 → Warning (toggle with `check_pfc`) | Warning |
| `ub_nic` | `UBNicAbnormal` | hrn5 state/phys_state ≠ ACTIVE/LinkUp or netdev operstate down → Critical; error-class ethtool counter deltas > 0 → Warning | Critical / Warning |
| `collect` | `UBCollectionFailed` | sysfs, DCMI port enumeration, hccn_tool dev_info/speed or ethtool failure on every port, > 3 stale rounds | Critical |

Levels follow `docs/errors-categorization.md`: **Fatal** kills the task, **Critical** cordons the node, **Warning** schedules a fix. `ub_lost`/`NPUDeviceLost` are Critical; the level mapping of *dropped-card fault codes* (Fatal) versus `device_lost` (Critical) is an open question recorded in the design doc §13.

## Collection and cadence

Each round (default 30 s) both components run in memory with an in-flight guard: a tick that arrives while the previous round is still running returns the last snapshot marked `stale`, and `collect` becomes Critical after more than 3 consecutive stale rounds.

- `ascend` reads, per card in parallel: health, error codes/descriptions, temperature, power, voltage, HBM, ECC, multi-utilization, boot status, IMU firmware version; plus driver/DCMI versions and `get_driver_health`. A typical round is ~0.2–0.6 s.
- `ubnet` reads sysfs `hrn5_*`, enumerates DCMI ports (mode 0 only), per-port packet statistics (52 counters each), `hccn_tool -g -dev_info`, and `ethtool -S` error-class counters. It also calls `hccn_tool -g -version` once per round. Every `slow_query_interval` (5 min) it additionally runs `hccn_tool -g -speed` on every port; those values are cached and carried forward on the rounds in between.
- Counters judged by delta (`hbm_ecc`, `ub_errors`, `ub_pfc`, `ub_nic`) are compared against the previous round. A one-shot CLI run double-samples after `one_shot_delta_window` (default 10 s) so a single invocation still reports non-zero deltas; the daemon does not.

Timeouts: `sichek ascend` uses `consts.CmdTimeout` (30 s), `sichek ubnet` uses `consts.UbnetCmdTimeout` (60 s, because a cold round includes the slow sweep).

## Metrics and snapshot

Every metric is exported with the `node` label; the reset happens every round so a vanished card or port does not keep a stale series.

| prefix `sichek_ascend_` | labels | notes |
|---|---|---|
| `device_count`, `device_count_expected` | — | |
| `health_code`, `fault_code_count`, `temperature_celsius`, `power_watts`, `voltage_volts` | `device` | not emitted when that field's read failed |
| `hbm_total_mib`, `hbm_used_mib`, `hbm_temperature_celsius` | `device`, `kind` (`total`/`used`/`temperature`) | |
| `hbm_ecc_errors` | `device`, `scope` (`current`/`lifetime`), `kind` (`single_bit`/`double_bit`) | |
| `hbm_isolated_pages` | `device`, `kind` | |
| `aic_utilization_percent`, `aiv_utilization_percent`, `aicore_utilization_percent`, `npu_utilization_percent` | `device` | from `get_device_multi_utilization_rate` |
| `collection_success`, `last_success_timestamp_seconds` | `source` (`inventory`, `health`, `fault`, `ecc`, `telemetry`) | partial failures keep `collection_success` 1 and set `partial` on the snapshot state |

| prefix `sichek_ubnet_` | labels | notes |
|---|---|---|
| `port_up`, `port_speed_gbps`, `port_lane_width` | `device`, `udie`, `port` | |
| `port_counter` | `device`, `udie`, `port`, `counter` | all 52 counters of `dcmi_port_pkt_stats_info` |
| `hrn5_up`, `hrn5_rate_gbps` | `port` | from sysfs `state`/`phys_state`, `rate` |
| `nic_counter` | `port`, `counter` | error-class `ethtool -S` subset (names containing crc/err/drop/pause/pfc/discard/fifo/miss/timeout/reset/flap/down) plus the 13 counters judged by `ub_nic` |
| `collection_success`, `last_success_timestamp_seconds` | `source` (`sysfs`, `ports`, `counters`, `link`, `speed`, `nic`) | |

The collector snapshots (`components["ascend"]`, `components["ubnet"]`) are written into `snapshot.json`. Note that each port carries all 52 counters; the snapshot is about 0.7 MB on an 8-card / 136-port node. Daemon-side checker results are exported uniformly as `sichek_<item>_<ErrorName>`; no component-specific alert metric is added here.
