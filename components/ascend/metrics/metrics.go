package metrics

import (
	"fmt"
	"github.com/scitix/sichek/components/ascend/collector"
	common "github.com/scitix/sichek/metrics"
)

const MetricPrefix = "sichek_ascend"

type Metrics struct {
	device, health, fault, temperature, power, voltage, hbm, ecc, collection *common.GaugeVecMetricExporter
}

func New() *Metrics {
	return &Metrics{device: common.NewGaugeVecMetricExporter(MetricPrefix, nil), health: common.NewGaugeVecMetricExporter(MetricPrefix, []string{"device"}), fault: common.NewGaugeVecMetricExporter(MetricPrefix, []string{"device"}), temperature: common.NewGaugeVecMetricExporter(MetricPrefix, []string{"device"}), power: common.NewGaugeVecMetricExporter(MetricPrefix, []string{"device"}), voltage: common.NewGaugeVecMetricExporter(MetricPrefix, []string{"device"}), hbm: common.NewGaugeVecMetricExporter(MetricPrefix, []string{"device", "kind"}), ecc: common.NewGaugeVecMetricExporter(MetricPrefix, []string{"device", "scope", "kind"}), collection: common.NewGaugeVecMetricExporter(MetricPrefix, []string{"source"})}
}
func (m *Metrics) Export(s *collector.Snapshot) {
	if s == nil {
		return
	}
	m.device.SetMetric("device_count", nil, float64(s.DeviceCount))
	m.device.SetMetric("device_count_expected", nil, float64(s.ExpectedCount))
	for _, d := range s.Devices {
		label := []string{itoa(d.ID)}
		m.health.SetMetric("health_code", label, float64(d.Health))
		m.fault.SetMetric("fault_code_count", label, float64(len(d.FaultCodes)))
		if d.Temperature != nil {
			m.temperature.SetMetric("temperature_celsius", label, float64(*d.Temperature))
		}
		if d.Power != nil {
			m.power.SetMetric("power_watts", label, float64(*d.Power))
		}
		if d.Voltage != nil {
			m.voltage.SetMetric("voltage_volts", label, float64(*d.Voltage))
		}
		if d.HBM != nil {
			m.hbm.SetMetric("hbm_total_mib", []string{itoa(d.ID), "total"}, float64(d.HBM.TotalMiB))
			m.hbm.SetMetric("hbm_used_mib", []string{itoa(d.ID), "used"}, float64(d.HBM.UsedMiB))
			m.hbm.SetMetric("hbm_temperature_celsius", []string{itoa(d.ID), "temperature"}, float64(d.HBM.TemperatureCelsius))
		}
		if d.ECC != nil {
			m.ecc.SetMetric("hbm_ecc_errors", []string{itoa(d.ID), "current", "single_bit"}, float64(d.ECC.SingleBit))
			m.ecc.SetMetric("hbm_ecc_errors", []string{itoa(d.ID), "current", "double_bit"}, float64(d.ECC.DoubleBit))
			m.ecc.SetMetric("hbm_ecc_errors", []string{itoa(d.ID), "lifetime", "single_bit"}, float64(d.ECC.TotalSingleBit))
			m.ecc.SetMetric("hbm_ecc_errors", []string{itoa(d.ID), "lifetime", "double_bit"}, float64(d.ECC.TotalDoubleBit))
		}
	}
	for source, state := range s.Collection {
		v := 0.0
		if state.Success {
			v = 1
		}
		m.collection.SetMetric("collection_success", []string{source}, v)
	}
}
func itoa(v int) string { return fmt.Sprintf("%d", v) }
