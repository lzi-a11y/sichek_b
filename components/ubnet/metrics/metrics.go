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
	"fmt"
	"math"
	"sync"

	"github.com/scitix/sichek/components/ubnet/collector"
	common "github.com/scitix/sichek/metrics"
)

const MetricPrefix = "sichek_ubnet"

// finite maps NaN and ±Inf to 0. Every numeric value written to a gauge goes
// through it so a corrupted reading can never poison a Prometheus scrape.
func finite(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

// portSpeed is the last speed/lane width a slow sweep reported for one port.
type portSpeed struct{ speedGbps, width int }

type Metrics struct {
	port, hrn5, nic, counters, collection *common.GaugeVecMetricExporter
	// mu guards speed. The exporters have their own lock, the cache does not.
	mu    sync.Mutex
	speed map[collector.PortKey]portSpeed
}

func New() *Metrics {
	return &Metrics{
		port:       common.NewGaugeVecMetricExporter(MetricPrefix, []string{"device", "udie", "port"}),
		hrn5:       common.NewGaugeVecMetricExporter(MetricPrefix, []string{"port"}),
		nic:        common.NewGaugeVecMetricExporter(MetricPrefix, []string{"port", "counter"}),
		counters:   common.NewGaugeVecMetricExporter(MetricPrefix, []string{"device", "udie", "port", "counter"}),
		collection: common.NewGaugeVecMetricExporter(MetricPrefix, []string{"source"}),
		speed:      map[collector.PortKey]portSpeed{},
	}
}

// metricRef names one metric this package can emit together with the exporter
// that owns it. Export resets every entry before writing a round's values, so
// a port that disappeared never keeps a stale series. A new metric must be
// added here; TestEveryExportedMetricIsListedForReset fails otherwise.
type metricRef struct {
	exporter *common.GaugeVecMetricExporter
	name     string
}

func (m *Metrics) metricRefs() []metricRef {
	return []metricRef{
		{m.port, "port_up"},
		{m.port, "port_speed_gbps"},
		{m.port, "port_lane_width"},
		{m.counters, "port_counter"},
		{m.hrn5, "hrn5_up"},
		{m.hrn5, "hrn5_rate_gbps"},
		{m.nic, "nic_counter"},
		{m.collection, "collection_success"},
		{m.collection, "last_success_timestamp_seconds"},
	}
}

// judgedNIC is the set of counters the ub_nic checker judges. They are
// exported regardless of the error-class filter.
var judgedNIC = func() map[string]bool {
	out := make(map[string]bool, len(collector.JudgedNICFields))
	for _, name := range collector.JudgedNICFields {
		out[name] = true
	}
	return out
}()

func (m *Metrics) Export(s *collector.Snapshot) {
	if s == nil {
		return
	}
	for _, ref := range m.metricRefs() {
		ref.exporter.ResetMetric(ref.name)
	}

	// The collector now back-fills the last swept speed/lane width into every
	// PortSnapshot, so the snapshot is the source of truth. This cache is a
	// second line of defence for snapshots that were not produced by the
	// collector (e.g. an older snapshot replayed by a caller): keep the last
	// known value per port and re-emit it while the port is present; a port
	// that is gone is dropped, and one never swept gets no invented value.
	m.mu.Lock()
	next := make(map[collector.PortKey]portSpeed, len(s.Ports))
	for _, p := range s.Ports {
		cached := m.speed[p.Key]
		if p.SpeedGbps > 0 {
			cached.speedGbps = p.SpeedGbps
		}
		if p.Width > 0 {
			cached.width = p.Width
		}
		if cached.speedGbps > 0 || cached.width > 0 {
			next[p.Key] = cached
		}
	}
	m.speed = next
	m.mu.Unlock()

	for _, p := range s.Ports {
		labels := []string{fmt.Sprint(p.Key.Device), fmt.Sprint(p.Key.UDie), fmt.Sprint(p.Key.Port)}
		up := 0.
		if p.LinkStatus == "UP" {
			up = 1
		}
		m.port.SetMetric("port_up", labels, finite(up))
		if sp := next[p.Key]; sp.speedGbps > 0 {
			m.port.SetMetric("port_speed_gbps", labels, finite(float64(sp.speedGbps)))
		}
		if sp := next[p.Key]; sp.width > 0 {
			m.port.SetMetric("port_lane_width", labels, finite(float64(sp.width)))
		}
		// Port counters are exported as collected: the error-class narrowing
		// applies to NIC counters only.
		for k, v := range p.Counters {
			// labels has len 3 / cap 3, so appending never writes into it;
			// the full slice expression states that intent to the reader.
			m.counters.SetMetric("port_counter", append(labels[:3:3], k), finite(float64(v)))
		}
	}
	for _, p := range s.HostPorts {
		up := 0.
		if p.State == "4: ACTIVE" && p.PhysState == "5: LinkUp" {
			up = 1
		}
		m.hrn5.SetMetric("hrn5_up", []string{p.Name}, finite(up))
		if p.RateGbps > 0 {
			m.hrn5.SetMetric("hrn5_rate_gbps", []string{p.Name}, finite(float64(p.RateGbps)))
		}
		for k, v := range p.Counters {
			if !judgedNIC[k] && !collector.KeepNICCounter(k) {
				continue
			}
			m.nic.SetMetric("nic_counter", []string{p.Name, k}, finite(float64(v)))
		}
	}
	for source, state := range s.Collection {
		v := 0.
		if state.Success {
			v = 1
		}
		m.collection.SetMetric("collection_success", []string{source}, finite(v))
		// A source that failed or has never succeeded emits 0.
		last := 0.0
		if state.Success && !state.LastSuccess.IsZero() {
			last = finite(float64(state.LastSuccess.Unix()))
		}
		m.collection.SetMetric("last_success_timestamp_seconds", []string{source}, last)
	}
}
