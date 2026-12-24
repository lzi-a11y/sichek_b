package metrics

import (
	"fmt"
	"github.com/scitix/sichek/components/ubnet/collector"
	common "github.com/scitix/sichek/metrics"
)

const MetricPrefix = "sichek_ubnet"

type Metrics struct {
	port, hrn5, nic, counters, collection *common.GaugeVecMetricExporter
}

func New() *Metrics {
	return &Metrics{port: common.NewGaugeVecMetricExporter(MetricPrefix, []string{"device", "udie", "port"}), hrn5: common.NewGaugeVecMetricExporter(MetricPrefix, []string{"port"}), nic: common.NewGaugeVecMetricExporter(MetricPrefix, []string{"port", "counter"}), counters: common.NewGaugeVecMetricExporter(MetricPrefix, []string{"device", "udie", "port", "counter"}), collection: common.NewGaugeVecMetricExporter(MetricPrefix, []string{"source"})}
}
func (m *Metrics) Export(s *collector.Snapshot) {
	if s == nil {
		return
	}
	for _, p := range s.Ports {
		labels := []string{fmt.Sprint(p.Key.Device), fmt.Sprint(p.Key.UDie), fmt.Sprint(p.Key.Port)}
		up := 0.
		if p.LinkStatus == "UP" {
			up = 1
		}
		m.port.SetMetric("port_up", labels, up)
		if p.SpeedGbps > 0 {
			m.port.SetMetric("port_speed_gbps", labels, float64(p.SpeedGbps))
		}
		if p.Width > 0 {
			m.port.SetMetric("port_lane_width", labels, float64(p.Width))
		}
		for k, v := range p.Counters {
			m.counters.SetMetric("port_counter", append(labels, k), float64(v))
		}
	}
	for _, p := range s.HostPorts {
		up := 0.
		if p.State == "4: ACTIVE" && p.PhysState == "5: LinkUp" {
			up = 1
		}
		m.hrn5.SetMetric("hrn5_up", []string{p.Name}, up)
		for k, v := range p.Counters {
			m.nic.SetMetric("nic_counter", []string{p.Name, k}, float64(v))
		}
	}
	for source, state := range s.Collection {
		v := 0.
		if state.Success {
			v = 1
		}
		m.collection.SetMetric("collection_success", []string{source}, v)
	}
}
