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
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"github.com/scitix/sichek/components/ubnet/collector"
	"github.com/scitix/sichek/components/ubnet/config"
	"github.com/scitix/sichek/pkg/ascend/dcmi"
	"github.com/scitix/sichek/pkg/ascend/hccn"
	"github.com/scitix/sichek/pkg/ascend/sysfs"
	"github.com/stretchr/testify/require"
)

var (
	testOnce sync.Once
	testM    *Metrics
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

func key(dev, udie, port int) collector.PortKey {
	return collector.PortKey{Device: dev, UDie: udie, Port: port}
}

func upPort(k collector.PortKey) collector.PortSnapshot {
	return collector.PortSnapshot{Key: k, LinkStatus: "UP"}
}

func upHost(name string) collector.HostPortSnapshot {
	return collector.HostPortSnapshot{Name: name, State: "4: ACTIVE", PhysState: "5: LinkUp", Netdev: "ens" + name}
}

func okState(now time.Time) collector.CollectionState {
	return collector.CollectionState{Success: true, LastSuccess: now}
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

func readGaugeVec(t *testing.T, g *prometheus.GaugeVec) map[string]float64 {
	t.Helper()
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

// series reads one metric through the exporter that metricRefs lists for it,
// keyed by canonical label set (the exporter-appended node label is dropped).
func series(t *testing.T, m *Metrics, name string) map[string]float64 {
	t.Helper()
	for _, ref := range m.metricRefs() {
		if ref.name != name {
			continue
		}
		g, ok := ref.exporter.MetricsMap[MetricPrefix+"_"+name]
		require.True(t, ok, "metric %s is not registered", name)
		return readGaugeVec(t, g)
	}
	t.Fatalf("metric %s is not listed in metricRefs", name)
	return nil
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

func twoPortSnapshot(now time.Time) *collector.Snapshot {
	p0, p1 := upPort(key(0, 1, 0)), upPort(key(1, 1, 0))
	p0.SpeedGbps, p0.Width, p0.CapWidth, p0.SpeedStatus = 400, 4, 4, "normal"
	p1.SpeedGbps, p1.Width, p1.CapWidth, p1.SpeedStatus = 400, 4, 4, "normal"
	p0.Counters = map[string]uint64{"crc_error_sum": 1}
	p1.Counters = map[string]uint64{"crc_error_sum": 2}
	h0, h1 := upHost("hrn5_0"), upHost("hrn5_1")
	h0.RateGbps, h1.RateGbps = 400, 200
	h0.Counters = map[string]uint64{"rx_crc_errors": 1}
	h1.Counters = map[string]uint64{"rx_crc_errors": 2}
	return &collector.Snapshot{
		Time:      now,
		Ports:     []collector.PortSnapshot{p0, p1},
		HostPorts: []collector.HostPortSnapshot{h0, h1},
		Collection: map[string]collector.CollectionState{
			"sysfs": okState(now), "ports": okState(now), "counters": okState(now),
			"link": okState(now), "speed": okState(now), "nic": okState(now),
			"vanished": okState(now),
		},
	}
}

func TestExportResetsSeriesOfVanishedPorts(t *testing.T) {
	m := testMetrics(t)
	now := time.Now()

	m.Export(twoPortSnapshot(now))
	before := gathered(t, MetricPrefix+"_")
	require.Len(t, before[MetricPrefix+"_port_up"], 2)
	require.Len(t, before[MetricPrefix+"_port_speed_gbps"], 2)
	require.Len(t, before[MetricPrefix+"_port_lane_width"], 2)
	require.Len(t, before[MetricPrefix+"_port_counter"], 2)
	require.Len(t, before[MetricPrefix+"_hrn5_up"], 2)
	require.Len(t, before[MetricPrefix+"_hrn5_rate_gbps"], 2)
	require.Len(t, before[MetricPrefix+"_nic_counter"], 2)
	require.Len(t, before[MetricPrefix+"_collection_success"], 7)

	second := twoPortSnapshot(now)
	second.Ports = second.Ports[1:]
	second.HostPorts = second.HostPorts[1:]
	delete(second.Collection, "vanished")
	m.Export(second)

	after := gathered(t, MetricPrefix+"_")
	require.NotEmpty(t, after)
	for name, set := range after {
		for _, labels := range set {
			require.NotEqual(t, "0", labels["device"], "stale series for vanished device 0 in %s: %v", name, labels)
			require.NotEqual(t, "hrn5_0", labels["port"], "stale series for vanished host port hrn5_0 in %s: %v", name, labels)
			require.NotEqual(t, "vanished", labels["source"], "stale series for vanished source in %s", name)
		}
	}
	require.Len(t, after[MetricPrefix+"_port_up"], 1)
	require.Len(t, after[MetricPrefix+"_port_speed_gbps"], 1)
	require.Len(t, after[MetricPrefix+"_port_lane_width"], 1)
	require.Len(t, after[MetricPrefix+"_port_counter"], 1)
	require.Len(t, after[MetricPrefix+"_hrn5_up"], 1)
	require.Len(t, after[MetricPrefix+"_hrn5_rate_gbps"], 1)
	require.Len(t, after[MetricPrefix+"_nic_counter"], 1)
	require.Len(t, after[MetricPrefix+"_collection_success"], 6)

	// The speed cache must have dropped the vanished port too: a later round
	// that still lacks it must not resurrect its series.
	m.Export(second)
	require.Equal(t, map[string]float64{"device=1,port=0,udie=1": 400}, series(t, m, "port_speed_gbps"))
}

// A metric that Export writes but metricRefs does not list would never be
// reset, so this test fails as soon as one is added without listing it.
func TestEveryExportedMetricIsListedForReset(t *testing.T) {
	m := testMetrics(t)
	m.Export(twoPortSnapshot(time.Now()))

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

func TestExportSpeedCacheKeepsSeriesBetweenSlowSweeps(t *testing.T) {
	m := testMetrics(t)
	now := time.Now()
	lbl0, lbl1 := "device=0,port=0,udie=1", "device=1,port=0,udie=1"

	// Slow round: both ports swept at 400 / X4.
	slow := twoPortSnapshot(now)
	m.Export(slow)
	require.Equal(t, map[string]float64{lbl0: 400, lbl1: 400}, series(t, m, "port_speed_gbps"))
	require.Equal(t, map[string]float64{lbl0: 4, lbl1: 4}, series(t, m, "port_lane_width"))

	// Non-slow round: the snapshot carries no speed fields, the cache does.
	nonSlow := twoPortSnapshot(now)
	for i := range nonSlow.Ports {
		nonSlow.Ports[i].SpeedGbps, nonSlow.Ports[i].Width, nonSlow.Ports[i].CapWidth, nonSlow.Ports[i].SpeedStatus = 0, 0, 0, ""
	}
	delete(nonSlow.Collection, "speed")
	m.Export(nonSlow)
	require.Equal(t, map[string]float64{lbl0: 400, lbl1: 400}, series(t, m, "port_speed_gbps"))
	require.Equal(t, map[string]float64{lbl0: 4, lbl1: 4}, series(t, m, "port_lane_width"))

	// Slow round whose sweep failed for port 1 keeps the last known value.
	partial := twoPortSnapshot(now)
	partial.Ports[1].SpeedGbps, partial.Ports[1].Width, partial.Ports[1].CapWidth, partial.Ports[1].SpeedStatus = 0, 0, 0, ""
	partial.Collection["speed"] = collector.CollectionState{Error: "speed sweep failed on 1/2 ports"}
	m.Export(partial)
	require.Equal(t, map[string]float64{lbl0: 400, lbl1: 400}, series(t, m, "port_speed_gbps"))

	// A new successful sweep replaces the cached value.
	degraded := twoPortSnapshot(now)
	degraded.Ports[1].SpeedGbps, degraded.Ports[1].Width = 200, 2
	m.Export(degraded)
	require.Equal(t, map[string]float64{lbl0: 400, lbl1: 200}, series(t, m, "port_speed_gbps"))
	require.Equal(t, map[string]float64{lbl0: 4, lbl1: 2}, series(t, m, "port_lane_width"))
	m.Export(nonSlow)
	require.Equal(t, map[string]float64{lbl0: 400, lbl1: 200}, series(t, m, "port_speed_gbps"))

	// Only port 0 is still present: port 1 is dropped, on this round and the next.
	onlyPort0 := nonSlow
	onlyPort0.Ports = nonSlow.Ports[:1]
	m.Export(onlyPort0)
	require.Equal(t, map[string]float64{lbl0: 400}, series(t, m, "port_speed_gbps"))
	require.Equal(t, map[string]float64{lbl0: 4}, series(t, m, "port_lane_width"))
	m.Export(onlyPort0)
	require.Equal(t, map[string]float64{lbl0: 400}, series(t, m, "port_speed_gbps"))

	// A port that never had a successful sweep gets no invented value.
	never := &collector.Snapshot{Ports: []collector.PortSnapshot{upPort(key(2, 1, 0))}, Collection: map[string]collector.CollectionState{}}
	m.Export(never)
	require.Empty(t, series(t, m, "port_speed_gbps"))
	require.Empty(t, series(t, m, "port_lane_width"))
	require.Equal(t, map[string]float64{"device=2,port=0,udie=1": 1}, series(t, m, "port_up"))
}

func TestExportNICCounterFilter(t *testing.T) {
	m := testMetrics(t)
	snap := &collector.Snapshot{HostPorts: []collector.HostPortSnapshot{{
		Name: "hrn5_0",
		Counters: map[string]uint64{
			"rx_bytes": 1, "tx_bytes": 2, "rx_packets": 3, "tx_packets": 4, "rx_unicast_packets": 5, "rx_jabbers": 6,
			"rx_crc_errors": 7, "rx_errors": 8, "link_down_events_phy": 9, "netdev_tx_timeout": 10, "tx_pause": 11,
		},
	}}}
	m.Export(snap)
	require.Equal(t, map[string]float64{
		"counter=link_down_events_phy,port=hrn5_0": 9,
		"counter=netdev_tx_timeout,port=hrn5_0":    10,
		"counter=rx_crc_errors,port=hrn5_0":        7,
		"counter=rx_errors,port=hrn5_0":            8,
		"counter=tx_pause,port=hrn5_0":             11,
	}, series(t, m, "nic_counter"))
	// Every field the ub_nic checker judges survives the metric-side filter.
	for _, name := range collector.JudgedNICFields {
		require.True(t, collector.KeepNICCounter(name), name)
	}
}

func TestExportPortCountersAreNotFiltered(t *testing.T) {
	m := testMetrics(t)
	p := upPort(key(0, 1, 0))
	p.Counters = map[string]uint64{"crc_error_sum": 1, "core_mib_rxpkts": 2, "core_mib_txpkts": 3, "route_err_cnt_rx": 4}
	m.Export(&collector.Snapshot{Ports: []collector.PortSnapshot{p}})
	require.Equal(t, map[string]float64{
		"counter=core_mib_rxpkts,device=0,port=0,udie=1":  2,
		"counter=core_mib_txpkts,device=0,port=0,udie=1":  3,
		"counter=crc_error_sum,device=0,port=0,udie=1":    1,
		"counter=route_err_cnt_rx,device=0,port=0,udie=1": 4,
	}, series(t, m, "port_counter"))
}

func TestExportLastSuccessTimestamp(t *testing.T) {
	m := testMetrics(t)
	now := time.Now()
	snap := &collector.Snapshot{
		Ports:     []collector.PortSnapshot{upPort(key(0, 1, 0))},
		HostPorts: []collector.HostPortSnapshot{upHost("hrn5_0")},
		Collection: map[string]collector.CollectionState{
			"sysfs":    okState(now),
			"ports":    {Error: "boom"},
			"counters": {Success: false, Error: "boom", LastSuccess: now},
			"link":     okState(now),
			"speed":    okState(now),
			"nic":      {},
		},
	}
	m.Export(snap)
	got := series(t, m, "last_success_timestamp_seconds")
	require.Len(t, got, 6, "only the sources present in the snapshot are emitted")
	require.Equal(t, float64(now.Unix()), got["source=sysfs"])
	require.Greater(t, got["source=sysfs"], float64(0))
	require.Equal(t, float64(now.Unix()), got["source=link"])
	require.Equal(t, float64(now.Unix()), got["source=speed"])
	for _, source := range []string{"ports", "counters", "nic"} {
		require.Equal(t, float64(0), got["source="+source], source)
	}
	require.Equal(t, map[string]float64{
		"source=sysfs": 1, "source=ports": 0, "source=counters": 0,
		"source=link": 1, "source=speed": 1, "source=nic": 0,
	}, series(t, m, "collection_success"))
}

func TestFinite(t *testing.T) {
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
	up := upPort(key(2, 1, 3))
	down := upPort(key(3, 0, 1))
	down.LinkStatus = "DOWN"
	host := upHost("hrn5_0")
	other := collector.HostPortSnapshot{Name: "hrn5_1", State: "1: DOWN", PhysState: "3: Disabled"}
	m.Export(&collector.Snapshot{
		Ports:     []collector.PortSnapshot{up, down},
		HostPorts: []collector.HostPortSnapshot{host, other},
		Collection: map[string]collector.CollectionState{
			"sysfs": {Success: true}, "ports": {Success: false, Error: "boom"},
		},
	})
	require.Equal(t, map[string]float64{
		"device=2,port=3,udie=1": 1,
		"device=3,port=1,udie=0": 0,
	}, series(t, m, "port_up"))
	require.Equal(t, map[string]float64{"port=hrn5_0": 1, "port=hrn5_1": 0}, series(t, m, "hrn5_up"))
	require.Equal(t, map[string]float64{"source=sysfs": 1, "source=ports": 0}, series(t, m, "collection_success"))
}

func TestExportNilSnapshotIsNoop(t *testing.T) {
	m := testMetrics(t)
	m.Export(twoPortSnapshot(time.Now()))
	m.Export(nil)
	require.Len(t, series(t, m, "port_up"), 2, "a nil snapshot must not reset anything")
}

// End-to-end through the real collector: the sysfs rate string is parsed into
// RateGbps and exported as hrn5_rate_gbps.
type fakeSysfs struct{ ports []sysfs.Port }

func (f fakeSysfs) Ports() ([]sysfs.Port, error)       { return f.ports, nil }
func (f fakeSysfs) NetdevState(string) (string, error) { return "up", nil }

type fakeHCCN struct{}

func (fakeHCCN) DevInfo(_ context.Context, id int) (hccn.DevInfo, error) {
	return hccn.DevInfo{Device: id, Ports: []hccn.LinkInfo{{Device: id, UDie: 1, Port: 0, LinkStatus: "UP", SpeedAbilityGbps: 400}}}, nil
}
func (fakeHCCN) Speed(_ context.Context, id, udie, port int) (hccn.SpeedInfo, error) {
	return hccn.SpeedInfo{Device: id, UDie: udie, Port: port, SpeedGbps: 400, CapWidth: 4, Width: 4, Status: "normal"}, nil
}
func (fakeHCCN) Version(context.Context, int) (hccn.VersionInfo, error) {
	return hccn.VersionInfo{}, nil
}

type fakeStats struct{}

func (fakeStats) Stats(context.Context, string) (map[string]uint64, error) {
	return map[string]uint64{"rx_bytes": 1, "rx_crc_errors": 2}, nil
}

func TestExportHRN5RateFromSysfsRateString(t *testing.T) {
	m := testMetrics(t)
	sys := fakeSysfs{ports: []sysfs.Port{
		{Name: "hrn5_0", Rate: "400 Gb/sec (8X HDR)", Netdev: "ens0f0"},
		{Name: "hrn5_1", Rate: "200Gb/sec", Netdev: "ens0f1"},
		{Name: "hrn5_2", Rate: "100 Gb/sec (4X FDR)", Netdev: "ens0f2"},
		{Name: "hrn5_3", Rate: "", Netdev: "ens0f3"},
		{Name: "hrn5_4", Rate: "garbage", Netdev: "ens0f4"},
		{Name: "hrn5_5", Rate: "1000 Mb/sec", Netdev: "ens0f5"},
	}}
	snap, err := collector.New(&dcmi.Mock{}, fakeHCCN{}, sys, fakeStats{}, &config.UbnetSpec{}, 10).Collect(context.Background())
	require.NoError(t, err)
	m.Export(snap)

	require.Equal(t, map[string]float64{"port=hrn5_0": 400, "port=hrn5_1": 200, "port=hrn5_2": 100}, series(t, m, "hrn5_rate_gbps"))
	require.Len(t, series(t, m, "hrn5_up"), 6)
	// The collector narrowed the fake's unfiltered counters: rx_bytes is gone,
	// rx_crc_errors is exported for every host port.
	wantNIC := map[string]float64{}
	for i := 0; i < 6; i++ {
		wantNIC["counter=rx_crc_errors,port=hrn5_"+strconv.Itoa(i)] = 2
	}
	require.Equal(t, wantNIC, series(t, m, "nic_counter"))
	for source, state := range snap.Collection {
		require.True(t, state.Success, source)
		require.Equal(t, float64(state.LastSuccess.Unix()), series(t, m, "last_success_timestamp_seconds")["source="+source], source)
	}
}
