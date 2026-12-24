package ascend

import (
	"strings"
	"testing"

	"github.com/scitix/sichek/components/ascend/collector"
	"github.com/scitix/sichek/components/common"
	"github.com/stretchr/testify/require"
)

func TestFormatSummaryShowsAscendOverviewAndCheckers(t *testing.T) {
	result := &common.Result{Checkers: []*common.CheckerResult{{Name: "device_lost", ErrorName: "NPUDeviceLost", Status: "normal", Level: "info"}, {Name: "fault_code", ErrorName: "NPUFaultCode", Status: "normal", Level: "info"}}}
	text := formatSummary(&collector.Snapshot{DeviceCount: 8, ExpectedCount: 8, Devices: []collector.DeviceSnapshot{{ID: 0, Health: 0}}}, result)
	require.Contains(t, text, "NPU devices: 8/8")
	require.Contains(t, text, "NPUFaultCode")
	require.Contains(t, text, "PASS")
}

func TestFormatSummaryShowsAscendAbnormalDetail(t *testing.T) {
	result := &common.Result{Checkers: []*common.CheckerResult{{Name: "fault_code", ErrorName: "NPUFaultCode", Status: "abnormal", Level: "critical", Device: "3", Detail: "device 3 code 0x40F84E00"}}}
	text := formatSummary(&collector.Snapshot{DeviceCount: 7, ExpectedCount: 8}, result)
	require.Contains(t, text, "CRITICAL")
	require.Contains(t, text, "device=3")
	require.True(t, strings.Contains(text, "0x40F84E00"))
}
