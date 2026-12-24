package collector

import (
	"context"
	"testing"

	"github.com/scitix/sichek/components/ubnet/config"
	"github.com/scitix/sichek/pkg/ascend/dcmi"
	"github.com/scitix/sichek/pkg/ascend/hccn"
	"github.com/scitix/sichek/pkg/ascend/sysfs"
	"github.com/stretchr/testify/require"
)

func TestCollectorFiltersModeTwoAndCollectsPortStats(t *testing.T) {
	m := &dcmi.Mock{IDs: []int{0}, PortsByID: map[int][]dcmi.PortInfo{0: {{Mode: 0, UDie: 1, Port: 0}, {Mode: 2, UDie: 1, Port: 8}}}, StatsByKey: map[string]dcmi.PortPktStats{"0/1/0": {CRCErrorSum: 10}}}
	runner := fakeHCCN{dev: map[int]hccn.DevInfo{0: {Device: 0, Ports: []hccn.LinkInfo{{Device: 0, UDie: 1, Port: 0, LinkStatus: "UP", SpeedAbilityGbps: 400}}}}}
	c := New(m, runner, fakeSysfs{ports: []sysfs.Port{{Name: "hrn5_0", State: "4: ACTIVE", PhysState: "5: LinkUp", Rate: "400 Gb/sec", Netdev: "ens0f0"}}}, fakeStats{}, &config.UbnetSpec{HRN5Count: 1, PortsPerDevice: 1})
	got, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.Len(t, got.Ports, 1)
	require.Equal(t, uint64(10), got.Ports[0].Counters["crc_error_sum"])
}

type fakeHCCN struct{ dev map[int]hccn.DevInfo }

func (f fakeHCCN) DevInfo(_ context.Context, id int) (hccn.DevInfo, error) { return f.dev[id], nil }
func (f fakeHCCN) Speed(_ context.Context, id, udie, port int) (hccn.SpeedInfo, error) {
	return hccn.SpeedInfo{Device: id, UDie: udie, Port: port, SpeedGbps: 400, CapWidth: 4, Width: 4, Status: "normal"}, nil
}
func (f fakeHCCN) Version(_ context.Context, _ int) (hccn.VersionInfo, error) {
	return hccn.VersionInfo{}, nil
}

type fakeSysfs struct{ ports []sysfs.Port }

func (f fakeSysfs) Ports() ([]sysfs.Port, error)       { return f.ports, nil }
func (f fakeSysfs) DavinciCount() int                  { return len(f.ports) }
func (f fakeSysfs) NetdevState(string) (string, error) { return "up", nil }

type fakeStats struct{}

func (fakeStats) Stats(context.Context, string) (map[string]uint64, error) {
	return map[string]uint64{}, nil
}
