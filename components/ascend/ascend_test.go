package ascend

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/scitix/sichek/components/ascend/collector"
	"github.com/scitix/sichek/components/ascend/config"
	"github.com/scitix/sichek/components/common"
	"github.com/scitix/sichek/consts"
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

func TestCollectionFailedResultIsCriticalCollectionChecker(t *testing.T) {
	r := collectionFailedResult(errors.New("open dcmi: libdcmi.so not found"))
	require.Equal(t, "abnormal", r.Status)
	require.Equal(t, "critical", r.Level)
	require.Len(t, r.Checkers, 1)
	require.Equal(t, "collect", r.Checkers[0].Name)
	require.Equal(t, "NPUCollectionFailed", r.Checkers[0].ErrorName)
	require.Equal(t, "abnormal", r.Checkers[0].Status)
	require.Equal(t, "critical", r.Checkers[0].Level)
	require.Contains(t, r.Checkers[0].Detail, "libdcmi.so not found")
}

func TestHealthCheckWithInitErrReportsCriticalWithoutGoError(t *testing.T) {
	comp := &component{
		ctx: context.Background(), cancel: func() {},
		cfg:         &config.AscendUserConfig{Ascend: config.DefaultConfig()},
		initErr:     errors.New("init dcmi: failed"),
		cacheBuffer: make([]*common.Result, 2),
		cacheInfo:   make([]common.Info, 2),
	}
	res, err := comp.HealthCheck(context.Background())
	require.NoError(t, err)
	require.NotNil(t, res)
	require.Equal(t, consts.StatusAbnormal, res.Status)
	require.Equal(t, consts.LevelCritical, res.Level)
	require.Len(t, res.Checkers, 1)
	require.Equal(t, "collect", res.Checkers[0].Name)
	cached, _ := comp.LastResult()
	require.Equal(t, res, cached)
	// Stop must tolerate a nil dcmi handle.
	comp.service = common.NewCommonService(context.Background(), comp.cfg, "ascend", time.Second, comp.HealthCheck)
	require.NoError(t, comp.Stop())
}

func TestFormatSummaryListsFieldErrors(t *testing.T) {
	result := &common.Result{Checkers: []*common.CheckerResult{{Name: "collect", ErrorName: "NPUCollectionFailed", Status: "normal", Level: "info"}}}
	snap := &collector.Snapshot{DeviceCount: 1, ExpectedCount: 1, Devices: []collector.DeviceSnapshot{{ID: 3, Errors: []collector.FieldError{{Field: "health", Error: "health failed with DCMI code -1"}}}}, VersionErrors: []collector.FieldError{{Field: "firmware_version", Error: "imu unavailable"}}}
	text := formatSummary(snap, result)
	require.Contains(t, text, "Device 3: health read failed: health failed with DCMI code -1")
	require.Contains(t, text, "firmware_version read failed: imu unavailable")
}
