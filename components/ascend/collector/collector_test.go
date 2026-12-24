package collector

import (
	"context"
	"errors"
	"testing"

	"github.com/scitix/sichek/components/ascend/config"
	"github.com/scitix/sichek/pkg/ascend/dcmi"
	"github.com/stretchr/testify/require"
)

func TestCollectorCollectsEightDevices(t *testing.T) {
	m := &dcmi.Mock{IDs: []int{0, 1, 2, 3, 4, 5, 6, 7}, HealthByID: map[int]uint32{}, TemperatureByID: map[int]int{}, HBMByID: map[int]dcmi.HBMInfo{}}
	for i := 0; i < 8; i++ {
		m.HealthByID[i] = 0
		m.TemperatureByID[i] = 50
		m.HBMByID[i] = dcmi.HBMInfo{MemorySize: 98304, MemoryUsage: 4896}
	}
	c := New(m, nil, &config.AscendSpec{DeviceCount: 8})
	got, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.Equal(t, 8, got.DeviceCount)
	require.Len(t, got.Devices, 8)
	require.True(t, got.Collection["inventory"].Success)
}

func TestCollectorZeroDevicesUsesSysfsCount(t *testing.T) {
	m := &dcmi.Mock{IDs: []int{}, Errors: map[string]error{}}
	c := New(m, fakeSysfs{count: 8}, &config.AscendSpec{DeviceCount: 8})
	got, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.Equal(t, 0, got.DeviceCount)
	require.False(t, got.DeviceLostEvidence)
}

func TestCollectorMarksFieldErrorWithoutReusingValue(t *testing.T) {
	m := &dcmi.Mock{IDs: []int{0}, TemperatureByID: map[int]int{0: 50}, Errors: map[string]error{"hbm:0": errors.New("hbm unavailable")}}
	c := New(m, nil, &config.AscendSpec{DeviceCount: 1})
	got, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.Len(t, got.Devices[0].Errors, 1)
	require.Nil(t, got.Devices[0].HBM)
}

type fakeSysfs struct{ count int }

func (f fakeSysfs) DavinciCount() int { return f.count }
