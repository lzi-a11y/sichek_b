package ubnet

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/scitix/sichek/components/common"
	"github.com/scitix/sichek/components/ubnet/collector"
	"github.com/scitix/sichek/components/ubnet/config"
	"github.com/scitix/sichek/consts"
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

func TestCollectionFailedResultIsCriticalCollectionChecker(t *testing.T) {
	r := collectionFailedResult(errors.New("open dcmi: libdcmi.so not found"))
	require.Equal(t, consts.StatusAbnormal, r.Status)
	require.Equal(t, consts.LevelCritical, r.Level)
	require.Len(t, r.Checkers, 1)
	require.Equal(t, "collect", r.Checkers[0].Name)
	require.Equal(t, "UBCollectionFailed", r.Checkers[0].ErrorName)
	require.Contains(t, r.Checkers[0].Detail, "libdcmi.so not found")
}

func TestHealthCheckWithInitErrReportsCriticalWithoutGoError(t *testing.T) {
	comp := &component{
		ctx: context.Background(), cancel: func() {},
		cfg:         &config.UbnetUserConfig{Ubnet: config.DefaultConfig()},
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
	require.Equal(t, "UBCollectionFailed", res.Checkers[0].ErrorName)
	cached, _ := comp.LastResult()
	require.Equal(t, res, cached)
	comp.service = common.NewCommonService(context.Background(), comp.cfg, consts.ComponentNameUbnet, time.Second, comp.HealthCheck)
	require.NoError(t, comp.Stop())
}
