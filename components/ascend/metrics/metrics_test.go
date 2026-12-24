/*
Copyright 2024 The Scitix Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/
package metrics

import (
	"context"
	"errors"
	"math"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"github.com/scitix/sichek/components/ascend/collector"
	"github.com/scitix/sichek/components/ascend/config"
	common "github.com/scitix/sichek/metrics"
	"github.com/scitix/sichek/pkg/ascend/dcmi"
	"github.com/stretchr/testify/require"
)

var (
	testOnce sync.Once
	testM    *Metrics
	errRead  = errors.New("read failed")
)

// testMetrics returns the package's single Metrics instance. SetMetric
// registers against the process-global default registry, so a second New() in
// this test binary would panic with a duplicate registration. Every test
// therefore shares one instance and starts by exporting its own snapshot
// (Export resets every metric first).
func testMetrics(t *testing.T) *Metrics {
	t.Helper()
	testOnce.Do(func() { testM = New() })
	return testM
}

func fullMock(ids ...int) *dcmi.Mock {
	m := &dcmi.Mock{
		IDs:             ids,
		Errors:          map[string]error{},
		HealthByID:      map[int]uint32{},
		ErrorsByID:      map[int][]uint64{},
		TemperatureByID: map[int]int{},
		PowerByID:       map[int]float32{},
		HBMByID:         map[int]dcmi.HBMInfo{},
		ECCByID:         map[int]dcmi.ECCInfo{},
		MultiUtilByID:   map[int]dcmi.UtilizationInfo{},
	}
	for _, id := range ids {
		m.HealthByID[id] = uint32(id + 1)
		m.ErrorsByID[id] = []uint64{uint64(0x40F84E00 + id)}
		m.TemperatureByID[id] = 50 + id
		m.PowerByID[id] = float32(100 + id)
		m.HBMByID[id] = dcmi.HBMInfo{MemorySize: 98304, MemoryUsage: 4896 + uint64(id), Temperature: 55 + id, BandwidthUtilRate: 7}
		m.ECCByID[id] = dcmi.ECCInfo{Enabled: true, SingleBit: 1, DoubleBit: 2, TotalSingleBit: 3, TotalDoubleBit: 4, SingleBitIsolatedPages: 5, DoubleBitIsolatedPages: 6}
		m.MultiUtilByID[id] = dcmi.UtilizationInfo{AIC: 11, AIV: 22, AICore: 33, NPU: 44}
	}
	return m
}

func collect(t *testing.T, m *dcmi.Mock) *collector.Snapshot {
	t.Helper()
	snap, err := collector.New(m, nil, &config.AscendSpec{DeviceCount: 8}).Collect(context.Background())
	require.NoError(t, err)
	return snap
}

// canon renders a label set as a stable string (sorted by label name).
func canon(labels map[string]string) string {
	keys := make([]string, 0, len(labels))
	for k := range labels {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+labels[k])
	}
	return strings.Join(parts, ",")
}

// metricSeries reads one metric through the exporter that owns it, keyed by
// its canonical label set (the exporter-appended node label is dropped).
func metricSeries(t *testing.T, m *Metrics, exporterName string, name string) map[string]float64 {
	t.Helper()
	var e *common.GaugeVecMetricExporter
	switch exporterName {
	case "device":
		e = m.device
	case "health":
		e = m.health
	case "fault":
		e = m.fault
	case "temperature":
		e = m.temperature
	case "power":
		e = m.power
	case "voltage":
		e = m.voltage
	case "hbm":
		e = m.hbm
	case "ecc":
		e = m.ecc
	case "isolated":
		e = m.isolated
	case "utilization":
		e = m.utilization
	case "collection":
		e = m.collection
	default:
		t.Fatalf("unknown exporter %q", exporterName)
	}
	g, ok := e.MetricsMap[MetricPrefix+"_"+name]
	require.True(t, ok, "metric %s is not registered", name)
	ch := make(chan prometheus.Metric)
	go func() {
		g.Collect(ch)
		close(ch)
	}()
	out := map[string]float64{}
	for metric := range ch {
		var pb dto.Metric
		require.NoError(t, metric.Write(&pb))
		labels := map[string]string{}
		for _, l := range pb.GetLabel() {
			if l.GetName() != "node" {
				labels[l.GetName()] = l.GetValue()
			}
		}
		out[canon(labels)] = pb.GetGauge().GetValue()
	}
	return out
}

// gathered returns metric family name -> label sets of every series in the
// default registry whose name starts with prefix.
func gathered(t *testing.T, prefix string) map[string][]map[string]string {
	t.Helper()
	families, err := prometheus.DefaultGatherer.Gather()
	require.NoError(t, err)
	out := map[string][]map[string]string{}
	for _, f := range families {
		if !strings.HasPrefix(f.GetName(), prefix) {
			continue
		}
		for _, metric := range f.GetMetric() {
			labels := map[string]string{}
			for _, l := range metric.GetLabel() {
				labels[l.GetName()] = l.GetValue()
			}
			out[f.GetName()] = append(out[f.GetName()], labels)
		}
	}
	return out
}

func TestExportResetsSeriesOfVanishedDevices(t *testing.T) {
	m := testMetrics(t)

	first := collect(t, fullMock(0, 1))
	first.Collection["vanished_source"] = collector.CollectionState{Success: true, LastSuccess: time.Now()}
	m.Export(first)
	before := gathered(t, MetricPrefix+"_")
	require.NotEmpty(t, before)
	for _, family := range []string{"health_code", "fault_code_count", "temperature_celsius", "power_watts", "voltage_volts",
		"hbm_total_mib", "hbm_used_mib", "hbm_temperature_celsius",
		"aic_utilization_percent", "aiv_utilization_percent", "aicore_utilization_percent", "npu_utilization_percent"} {
		require.Len(t, before[MetricPrefix+"_"+family], 2, "precondition: device 0 and 1 both export %s", family)
	}
	// hbm_ecc_errors has scope x kind labels and hbm_isolated_pages has kind:
	// 4 series per device.
	require.Len(t, before[MetricPrefix+"_hbm_ecc_errors"], 8)
	require.Len(t, before[MetricPrefix+"_hbm_isolated_pages"], 4)

	m.Export(collect(t, fullMock(1)))
	after := gathered(t, MetricPrefix+"_")
	require.NotEmpty(t, after)
	for name, series := range after {
		for _, labels := range series {
			require.NotEqual(t, "0", labels["device"], "stale series for vanished device 0 in %s: %v", name, labels)
			require.NotEqual(t, "vanished_source", labels["source"], "stale series for vanished source in %s", name)
		}
	}
	require.Len(t, after[MetricPrefix+"_health_code"], 1)
	require.Equal(t, "1", after[MetricPrefix+"_health_code"][0]["device"])
	require.Len(t, after[MetricPrefix+"_collection_success"], 5)
}

// A metric that Export writes but metricRefs does not list would never be
// reset, so this test fails as soon as one is added without listing it.
func TestEveryExportedMetricIsListedForReset(t *testing.T) {
	m := testMetrics(t)
	m.Export(collect(t, fullMock(0, 1)))

	listed := map[string]bool{}
	for _, ref := range m.metricRefs() {
		full := MetricPrefix + "_" + ref.name
		require.False(t, listed[full], "duplicate entry %s in metricRefs", full)
		listed[full] = true
	}
	exported := gathered(t, MetricPrefix+"_")
	require.NotEmpty(t, exported)
	for name := range exported {
		require.True(t, listed[name], "%s is exported but not listed in metricRefs, so it is never reset", name)
	}
	for name := range listed {
		require.Contains(t, exported, name, "%s is listed in metricRefs but never exported", name)
	}
}

func TestExportIsolatedPages(t *testing.T) {
	m := testMetrics(t)
	mock := fullMock(0, 1)
	mock.Errors["ecc:1"] = errRead
	m.Export(collect(t, mock))

	got := metricSeries(t, m, "isolated", "hbm_isolated_pages")
	require.Equal(t, map[string]float64{
		canon(map[string]string{"device": "0", "kind": "single_bit"}): 5,
		canon(map[string]string{"device": "0", "kind": "double_bit"}): 6,
	}, got, "a device whose ECC read failed emits no isolated-pages series")
}

func TestExportUtilization(t *testing.T) {
	m := testMetrics(t)
	mock := fullMock(0, 1)
	mock.MultiUtilByID[1] = dcmi.UtilizationInfo{}
	mock.Errors["multi_util:1"] = errRead
	m.Export(collect(t, mock))

	for name, want := range map[string]float64{
		"aic_utilization_percent":    11,
		"aiv_utilization_percent":    22,
		"aicore_utilization_percent": 33,
		"npu_utilization_percent":    44,
	} {
		require.Equal(t, map[string]float64{canon(map[string]string{"device": "0"}): want}, metricSeries(t, m, "utilization", name), name)
	}
}

func TestExportOmitsSeriesWhoseReadFailed(t *testing.T) {
	m := testMetrics(t)
	mock := fullMock(0, 1)
	mock.Errors["health:0"] = errRead
	mock.Errors["error_codes:1"] = errRead
	m.Export(collect(t, mock))

	// Device 0's health read failed: no health_code series for it, device 1 keeps its.
	got := metricSeries(t, m, "health", "health_code")
	require.Equal(t, map[string]float64{canon(map[string]string{"device": "1"}): 2}, got)
	// Device 1's fault-code read failed: no fault_code_count series for it; device 0's
	// fault_code_count is emitted as 0 when the read succeeded with an empty list.
	require.Equal(t, map[string]float64{canon(map[string]string{"device": "0"}): 1}, metricSeries(t, m, "fault", "fault_code_count"))

	// A device whose health read succeeded with value 0 still emits 0; an
	// empty fault list from a successful read still emits 0.
	mock = fullMock(0)
	mock.HealthByID[0] = 0
	mock.ErrorsByID[0] = nil
	m.Export(collect(t, mock))
	require.Equal(t, map[string]float64{canon(map[string]string{"device": "0"}): 0}, metricSeries(t, m, "health", "health_code"))
	require.Equal(t, map[string]float64{canon(map[string]string{"device": "0"}): 0}, metricSeries(t, m, "fault", "fault_code_count"))
}

func TestExportLastSuccessTimestamp(t *testing.T) {
	m := testMetrics(t)
	mock := fullMock(0)
	mock.Errors["health:0"] = errRead
	snap := collect(t, mock)
	require.False(t, snap.Collection["health"].Success)
	now := time.Now()
	snap.Collection["never"] = collector.CollectionState{}
	snap.Collection["failed_with_stamp"] = collector.CollectionState{Success: false, Error: "boom", LastSuccess: now}
	snap.Collection["ok"] = collector.CollectionState{Success: true, LastSuccess: now}
	m.Export(snap)

	got := metricSeries(t, m, "collection", "last_success_timestamp_seconds")
	require.Equal(t, float64(now.Unix()), got[canon(map[string]string{"source": "ok"})])
	require.Greater(t, got[canon(map[string]string{"source": "ok"})], float64(0))
	require.Equal(t, float64(now.Unix()), got[canon(map[string]string{"source": "inventory"})])
	for _, source := range []string{"health", "never", "failed_with_stamp"} {
		require.Equal(t, float64(0), got[canon(map[string]string{"source": source})], source)
	}
}

func TestExportFiniteGuard(t *testing.T) {
	m := testMetrics(t)
	mock := fullMock(0)
	mock.PowerByID[0] = float32(math.NaN())
	m.Export(collect(t, mock))
	require.Equal(t, map[string]float64{canon(map[string]string{"device": "0"}): 0}, metricSeries(t, m, "power", "power_watts"))

	mock.PowerByID[0] = float32(math.Inf(1))
	m.Export(collect(t, mock))
	require.Equal(t, map[string]float64{canon(map[string]string{"device": "0"}): 0}, metricSeries(t, m, "power", "power_watts"))

	mock.PowerByID[0] = float32(math.Inf(-1))
	m.Export(collect(t, mock))
	require.Equal(t, map[string]float64{canon(map[string]string{"device": "0"}): 0}, metricSeries(t, m, "power", "power_watts"))

	for _, tc := range []struct {
		in   float64
		want float64
	}{{math.NaN(), 0}, {math.Inf(1), 0}, {math.Inf(-1), 0}, {0, 0}, {12.5, 12.5}, {-3, -3}} {
		require.Equal(t, tc.want, finite(tc.in))
	}
}

// TestExportExistingMetricsUnchanged pins the names, labels and values that
// were exported before the reset/new-metric work.
func TestExportExistingMetricsUnchanged(t *testing.T) {
	m := testMetrics(t)
	m.Export(collect(t, fullMock(3)))

	require.Equal(t, map[string]float64{"": 1}, metricSeries(t, m, "device", "device_count"))
	require.Equal(t, map[string]float64{"": 8}, metricSeries(t, m, "device", "device_count_expected"))
	require.Equal(t, map[string]float64{canon(map[string]string{"device": "3"}): 4}, metricSeries(t, m, "health", "health_code"))
	require.Equal(t, map[string]float64{canon(map[string]string{"device": "3"}): 1}, metricSeries(t, m, "fault", "fault_code_count"))
	require.Equal(t, map[string]float64{canon(map[string]string{"device": "3"}): 53}, metricSeries(t, m, "temperature", "temperature_celsius"))
	require.Equal(t, map[string]float64{canon(map[string]string{"device": "3"}): 103}, metricSeries(t, m, "power", "power_watts"))
	require.Equal(t, map[string]float64{canon(map[string]string{"device": "3"}): 0}, metricSeries(t, m, "voltage", "voltage_volts"))
	require.Equal(t, map[string]float64{canon(map[string]string{"device": "3", "kind": "total"}): 98304}, metricSeries(t, m, "hbm", "hbm_total_mib"))
	require.Equal(t, map[string]float64{canon(map[string]string{"device": "3", "kind": "used"}): 4899}, metricSeries(t, m, "hbm", "hbm_used_mib"))
	require.Equal(t, map[string]float64{canon(map[string]string{"device": "3", "kind": "temperature"}): 58}, metricSeries(t, m, "hbm", "hbm_temperature_celsius"))
	require.Equal(t, map[string]float64{
		canon(map[string]string{"device": "3", "scope": "current", "kind": "single_bit"}):  1,
		canon(map[string]string{"device": "3", "scope": "current", "kind": "double_bit"}):  2,
		canon(map[string]string{"device": "3", "scope": "lifetime", "kind": "single_bit"}): 3,
		canon(map[string]string{"device": "3", "scope": "lifetime", "kind": "double_bit"}): 4,
	}, metricSeries(t, m, "ecc", "hbm_ecc_errors"))
	require.Equal(t, map[string]float64{
		canon(map[string]string{"source": "inventory"}): 1,
		canon(map[string]string{"source": "health"}):    1,
		canon(map[string]string{"source": "fault"}):     1,
		canon(map[string]string{"source": "ecc"}):       1,
		canon(map[string]string{"source": "telemetry"}): 1,
	}, metricSeries(t, m, "collection", "collection_success"))
}

func TestExportNilSnapshotIsNoop(t *testing.T) {
	m := testMetrics(t)
	m.Export(collect(t, fullMock(0)))
	m.Export(nil)
	require.Len(t, metricSeries(t, m, "health", "health_code"), 1, "a nil snapshot must not reset anything")
}
