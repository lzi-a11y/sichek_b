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

	"github.com/scitix/sichek/components/ascend/collector"
	common "github.com/scitix/sichek/metrics"
)

const MetricPrefix = "sichek_ascend"

// finite maps NaN and ±Inf to 0. Every numeric value written to a gauge goes
// through it so a corrupted reading can never poison a Prometheus scrape.
func finite(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

type Metrics struct {
	device, health, fault, temperature, power, voltage, hbm, ecc, isolated, utilization, collection *common.GaugeVecMetricExporter
}

func New() *Metrics {
	return &Metrics{
		device:      common.NewGaugeVecMetricExporter(MetricPrefix, nil),
		health:      common.NewGaugeVecMetricExporter(MetricPrefix, []string{"device"}),
		fault:       common.NewGaugeVecMetricExporter(MetricPrefix, []string{"device"}),
		temperature: common.NewGaugeVecMetricExporter(MetricPrefix, []string{"device"}),
		power:       common.NewGaugeVecMetricExporter(MetricPrefix, []string{"device"}),
		voltage:     common.NewGaugeVecMetricExporter(MetricPrefix, []string{"device"}),
		hbm:         common.NewGaugeVecMetricExporter(MetricPrefix, []string{"device", "kind"}),
		ecc:         common.NewGaugeVecMetricExporter(MetricPrefix, []string{"device", "scope", "kind"}),
		isolated:    common.NewGaugeVecMetricExporter(MetricPrefix, []string{"device", "kind"}),
		utilization: common.NewGaugeVecMetricExporter(MetricPrefix, []string{"device"}),
		collection:  common.NewGaugeVecMetricExporter(MetricPrefix, []string{"source"}),
	}
}

// metricRef names one metric this package can emit together with the exporter
// that owns it. Export resets every entry before writing a round's values, so
// a device that disappeared never keeps a stale series. A new metric must be
// added here; TestEveryExportedMetricIsListedForReset fails otherwise.
type metricRef struct {
	exporter *common.GaugeVecMetricExporter
	name     string
}

func (m *Metrics) metricRefs() []metricRef {
	return []metricRef{
		{m.device, "device_count"},
		{m.device, "device_count_expected"},
		{m.health, "health_code"},
		{m.fault, "fault_code_count"},
		{m.temperature, "temperature_celsius"},
		{m.power, "power_watts"},
		{m.voltage, "voltage_volts"},
		{m.hbm, "hbm_total_mib"},
		{m.hbm, "hbm_used_mib"},
		{m.hbm, "hbm_temperature_celsius"},
		{m.ecc, "hbm_ecc_errors"},
		{m.isolated, "hbm_isolated_pages"},
		{m.utilization, "aic_utilization_percent"},
		{m.utilization, "aiv_utilization_percent"},
		{m.utilization, "aicore_utilization_percent"},
		{m.utilization, "npu_utilization_percent"},
		{m.collection, "collection_success"},
		{m.collection, "last_success_timestamp_seconds"},
	}
}

func (m *Metrics) Export(s *collector.Snapshot) {
	if s == nil {
		return
	}
	for _, ref := range m.metricRefs() {
		ref.exporter.ResetMetric(ref.name)
	}
	m.device.SetMetric("device_count", nil, finite(float64(s.DeviceCount)))
	m.device.SetMetric("device_count_expected", nil, finite(float64(s.ExpectedCount)))
	for _, d := range s.Devices {
		label := []string{itoa(d.ID)}
		// Design §10: 字段读取失败时该序列不发布. health_code is emitted only
		// when the health read succeeded (a genuine health 0 still emits 0);
		// fault_code_count only when the device's fault-code read did not fail
		// (a successful read with an empty list still emits 0).
		if d.HealthOK {
			m.health.SetMetric("health_code", label, finite(float64(d.Health)))
		}
		if !hasFieldError(d, "fault_codes") {
			m.fault.SetMetric("fault_code_count", label, finite(float64(len(d.FaultCodes))))
		}
		if d.Temperature != nil {
			m.temperature.SetMetric("temperature_celsius", label, finite(float64(*d.Temperature)))
		}
		if d.Power != nil {
			m.power.SetMetric("power_watts", label, finite(float64(*d.Power)))
		}
		if d.Voltage != nil {
			m.voltage.SetMetric("voltage_volts", label, finite(float64(*d.Voltage)))
		}
		if d.HBM != nil {
			m.hbm.SetMetric("hbm_total_mib", []string{itoa(d.ID), "total"}, finite(float64(d.HBM.TotalMiB)))
			m.hbm.SetMetric("hbm_used_mib", []string{itoa(d.ID), "used"}, finite(float64(d.HBM.UsedMiB)))
			m.hbm.SetMetric("hbm_temperature_celsius", []string{itoa(d.ID), "temperature"}, finite(float64(d.HBM.TemperatureCelsius)))
		}
		if d.ECC != nil {
			m.ecc.SetMetric("hbm_ecc_errors", []string{itoa(d.ID), "current", "single_bit"}, finite(float64(d.ECC.SingleBit)))
			m.ecc.SetMetric("hbm_ecc_errors", []string{itoa(d.ID), "current", "double_bit"}, finite(float64(d.ECC.DoubleBit)))
			m.ecc.SetMetric("hbm_ecc_errors", []string{itoa(d.ID), "lifetime", "single_bit"}, finite(float64(d.ECC.TotalSingleBit)))
			m.ecc.SetMetric("hbm_ecc_errors", []string{itoa(d.ID), "lifetime", "double_bit"}, finite(float64(d.ECC.TotalDoubleBit)))
			m.isolated.SetMetric("hbm_isolated_pages", []string{itoa(d.ID), "single_bit"}, finite(float64(d.ECC.SingleBitIsolatedPages)))
			m.isolated.SetMetric("hbm_isolated_pages", []string{itoa(d.ID), "double_bit"}, finite(float64(d.ECC.DoubleBitIsolatedPages)))
		}
		if d.Utilization != nil {
			m.utilization.SetMetric("aic_utilization_percent", label, finite(float64(d.Utilization.AIC)))
			m.utilization.SetMetric("aiv_utilization_percent", label, finite(float64(d.Utilization.AIV)))
			m.utilization.SetMetric("aicore_utilization_percent", label, finite(float64(d.Utilization.AICore)))
			m.utilization.SetMetric("npu_utilization_percent", label, finite(float64(d.Utilization.NPU)))
		}
	}
	for source, state := range s.Collection {
		v := 0.0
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
func itoa(v int) string { return fmt.Sprintf("%d", v) }

func hasFieldError(d collector.DeviceSnapshot, field string) bool {
	for _, fe := range d.Errors {
		if fe.Field == field {
			return true
		}
	}
	return false
}
