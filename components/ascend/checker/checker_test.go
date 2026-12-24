package checker

import (
	"context"
	"testing"

	"github.com/scitix/sichek/components/ascend/collector"
	"github.com/scitix/sichek/components/ascend/config"
	"github.com/scitix/sichek/consts"
	"github.com/stretchr/testify/require"
)

func TestDeviceLostRequiresBothSources(t *testing.T) {
	checker := NewDeviceLostChecker(&config.AscendSpec{DeviceCount: 8}, func(*collector.Snapshot) int { return 7 })
	got, err := checker.Check(context.Background(), &collector.Snapshot{DeviceCount: 7, ExpectedCount: 8, DeviceLostEvidence: true})
	require.NoError(t, err)
	require.Equal(t, consts.StatusAbnormal, got.Status)
	require.Equal(t, consts.LevelCritical, got.Level)
}
func TestFaultCheckerUsesHighestLevel(t *testing.T) {
	checker := NewFaultCodeChecker(nil)
	got, err := checker.Check(context.Background(), &collector.Snapshot{Devices: []collector.DeviceSnapshot{{ID: 0, Health: 2, FaultCodes: []collector.FaultCode{{Code: 0x40F84E00}}}}})
	require.NoError(t, err)
	require.Equal(t, consts.StatusAbnormal, got.Status)
	require.Equal(t, consts.LevelFatal, got.Level)
}
