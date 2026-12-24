package checker

import (
	"context"
	"testing"

	"github.com/scitix/sichek/components/ubnet/collector"
	"github.com/scitix/sichek/components/ubnet/config"
	"github.com/scitix/sichek/consts"
	"github.com/stretchr/testify/require"
)

func TestUBLinkCheckerLevelsByDownPortCount(t *testing.T) {
	checker := NewUBLinkChecker()
	got, err := checker.Check(context.Background(), &collector.Snapshot{Ports: []collector.PortSnapshot{{Key: collector.PortKey{Device: 0, UDie: 0, Port: 1}, LinkStatus: "DOWN"}}})
	require.NoError(t, err)
	require.Equal(t, consts.StatusAbnormal, got.Status)
	require.Equal(t, consts.LevelWarning, got.Level)
}
func TestUBSpeedCheckerRejectsDegradedWidth(t *testing.T) {
	checker := NewUBSpeedChecker(&config.UbnetSpec{MinSpeedGbps: 400})
	got, err := checker.Check(context.Background(), &collector.Snapshot{Ports: []collector.PortSnapshot{{Key: collector.PortKey{Device: 0}, SpeedGbps: 200, CapWidth: 4, Width: 4, SpeedStatus: "normal"}}})
	require.NoError(t, err)
	require.Equal(t, consts.LevelCritical, got.Level)
}
