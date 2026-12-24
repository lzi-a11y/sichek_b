package ubnet

import (
	"testing"

	"github.com/scitix/sichek/components/common"
	"github.com/scitix/sichek/components/ubnet/collector"
	"github.com/stretchr/testify/require"
)

func TestFormatSummaryShowsUBOverviewAndCheckers(t *testing.T) {
	result := &common.Result{Checkers: []*common.CheckerResult{{Name: "ub_link", ErrorName: "UBPortDown", Status: "normal", Level: "info"}}}
	ports := make([]collector.PortSnapshot, 136)
	for i := range ports {
		ports[i].LinkStatus = "UP"
		ports[i].SpeedGbps = 400
	}
	hosts := make([]collector.HostPortSnapshot, 8)
	for i := range hosts {
		hosts[i].State = "4: ACTIVE"
		hosts[i].PhysState = "5: LinkUp"
	}
	text := formatSummary(&collector.Snapshot{Ports: ports, HostPorts: hosts}, result)
	require.Contains(t, text, "UB ports: 136/136 UP")
	require.Contains(t, text, "Speed: 136/136 at >=400Gbps")
	require.Contains(t, text, "hrn5: 8/8")
	require.Contains(t, text, "UBPortDown")
	require.Contains(t, text, "PASS")
}

func TestFormatSummaryShowsUBAbnormalPort(t *testing.T) {
	result := &common.Result{Checkers: []*common.CheckerResult{{Name: "ub_link", ErrorName: "UBPortDown", Status: "abnormal", Level: "critical", Device: "2/1/4", Detail: "2 UB ports are down"}}}
	text := formatSummary(&collector.Snapshot{Ports: []collector.PortSnapshot{{Key: collector.PortKey{Device: 2, UDie: 1, Port: 4}, LinkStatus: "DOWN"}}}, result)
	require.Contains(t, text, "CRITICAL")
	require.Contains(t, text, "device=2/1/4")
	require.Contains(t, text, "2 UB ports are down")
}
