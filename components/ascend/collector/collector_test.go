/*
Copyright 2024 The Scitix Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/
package collector

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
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

type fakeSysfs struct {
	count int
	err   error
}

func (f fakeSysfs) DavinciCount() (int, error) { return f.count, f.err }

func TestHealthCollectionFailsOnlyWhenAllDevicesFail(t *testing.T) {
	t.Run("all devices fail", func(t *testing.T) {
		m := &dcmi.Mock{IDs: []int{0, 1}, HealthByID: map[int]uint32{}, Errors: map[string]error{"health:0": errors.New("boom"), "health:1": errors.New("boom")}}
		got, err := New(m, nil, &config.AscendSpec{DeviceCount: 2}).Collect(context.Background())
		require.NoError(t, err)
		require.False(t, got.Collection["health"].Success)
		require.Equal(t, "health read failed on 2/2 devices", got.Collection["health"].Error)
		require.True(t, got.Collection["inventory"].Success)
		require.True(t, got.Collection["fault"].Success)
		require.True(t, got.Collection["ecc"].Success)
		require.True(t, got.Collection["telemetry"].Success)
	})
	t.Run("one device fails stays success", func(t *testing.T) {
		m := &dcmi.Mock{IDs: []int{0, 1}, HealthByID: map[int]uint32{0: 0, 1: 0}, Errors: map[string]error{"health:1": errors.New("boom")}}
		got, err := New(m, nil, &config.AscendSpec{DeviceCount: 2}).Collect(context.Background())
		require.NoError(t, err)
		require.True(t, got.Collection["health"].Success)
		require.True(t, got.Devices[0].HealthOK)
		require.False(t, got.Devices[1].HealthOK)
		require.Len(t, got.Devices[1].Errors, 1)
	})
}

func TestVersionErrorsDoNotEnterCollection(t *testing.T) {
	m := &dcmi.Mock{IDs: []int{0}, HealthByID: map[int]uint32{0: 0}, Errors: map[string]error{"component_version:0": errors.New("imu unavailable")}}
	got, err := New(m, nil, &config.AscendSpec{DeviceCount: 1}).Collect(context.Background())
	require.NoError(t, err)
	require.Nil(t, got.Firmware)
	require.Len(t, got.VersionErrors, 1)
	require.Equal(t, "firmware_version", got.VersionErrors[0].Field)
	require.NotContains(t, got.Collection, "firmware")
	require.NotContains(t, got.Collection, "versions")
}

func TestVersionCollectionSuccessful(t *testing.T) {
	m := &dcmi.Mock{IDs: []int{0}, HealthByID: map[int]uint32{0: 0}, ComponentVersionsByID: map[int]string{0: "9.2.0.105.200\x00"}}
	got, err := New(m, nil, &config.AscendSpec{DeviceCount: 1}).Collect(context.Background())
	require.NoError(t, err)
	require.NotNil(t, got.Firmware)
	require.Equal(t, "9.2.0.105.200", *got.Firmware)
	require.Empty(t, got.VersionErrors)
}

func TestHealthMinus8012AddsNoReadyFaultCode(t *testing.T) {
	m := &dcmi.Mock{IDs: []int{0}, Errors: map[string]error{"health:0": &dcmi.Error{Op: "health", Code: -8012}}}
	got, err := New(m, nil, &config.AscendSpec{DeviceCount: 1}).Collect(context.Background())
	require.NoError(t, err)
	require.False(t, got.Devices[0].HealthOK)
	require.Len(t, got.Devices[0].FaultCodes, 1)
	require.Equal(t, uint64(0x40F84E00), got.Devices[0].FaultCodes[0].Code)
	require.Len(t, got.Devices[0].Errors, 1)
}

func TestCollectorStaleRoundsCountedOnReturnedSnapshot(t *testing.T) {
	m := &dcmi.Mock{IDs: []int{0}, HealthByID: map[int]uint32{0: 0}}
	c := New(m, nil, &config.AscendSpec{DeviceCount: 1})
	first, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.False(t, first.Stale)
	require.Equal(t, 0, first.StaleRounds)
	c.mu.Lock()
	c.inFlight = true
	c.mu.Unlock()
	stale, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.True(t, stale.Stale)
	require.Equal(t, 1, stale.StaleRounds)
}

func TestECCDeltaBaselineGrowthAndReset(t *testing.T) {
	m := &dcmi.Mock{IDs: []int{0}, HealthByID: map[int]uint32{0: 0}, ECCByID: map[int]dcmi.ECCInfo{0: {Enabled: true, TotalSingleBit: 5, TotalDoubleBit: 1}}}
	c := New(m, nil, &config.AscendSpec{DeviceCount: 1})
	got, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.Len(t, got.ECCDelta, 1)
	require.True(t, got.ECCDelta[0].Baseline)

	m.ECCByID[0] = dcmi.ECCInfo{Enabled: true, TotalSingleBit: 8, TotalDoubleBit: 3, DoubleBitIsolatedPages: 1}
	got, err = c.Collect(context.Background())
	require.NoError(t, err)
	require.False(t, got.ECCDelta[0].Baseline)
	require.EqualValues(t, 3, got.ECCDelta[0].TotalSingleBitDelta)
	require.EqualValues(t, 2, got.ECCDelta[0].TotalDoubleBitDelta)
	require.EqualValues(t, 1, got.ECCDelta[0].DoubleBitIsolatedPagesDelta)

	// A counter reset yields delta 0 for that counter only; it is not a
	// whole-device baseline, and increases in other counters still show.
	m.ECCByID[0] = dcmi.ECCInfo{Enabled: true, TotalSingleBit: 0, TotalDoubleBit: 0}
	got, err = c.Collect(context.Background())
	require.NoError(t, err)
	require.False(t, got.ECCDelta[0].Baseline)
	require.EqualValues(t, 0, got.ECCDelta[0].TotalSingleBitDelta)
	require.EqualValues(t, 0, got.ECCDelta[0].TotalDoubleBitDelta)
	require.EqualValues(t, 0, got.ECCDelta[0].DoubleBitIsolatedPagesDelta)
}

func TestECCDeltaIsPerFieldWhenOnlyOneCounterDecreases(t *testing.T) {
	m := &dcmi.Mock{IDs: []int{0}, HealthByID: map[int]uint32{0: 0}, ECCByID: map[int]dcmi.ECCInfo{0: {Enabled: true, TotalSingleBit: 5}}}
	c := New(m, nil, &config.AscendSpec{DeviceCount: 1})
	_, err := c.Collect(context.Background())
	require.NoError(t, err)

	// Single-bit counter went backwards while double-bit and isolated pages rose.
	m.ECCByID[0] = dcmi.ECCInfo{Enabled: true, TotalSingleBit: 1, TotalDoubleBit: 2, DoubleBitIsolatedPages: 1}
	got, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.False(t, got.ECCDelta[0].Baseline)
	require.EqualValues(t, 0, got.ECCDelta[0].TotalSingleBitDelta)
	require.EqualValues(t, 2, got.ECCDelta[0].TotalDoubleBitDelta)
	require.EqualValues(t, 1, got.ECCDelta[0].DoubleBitIsolatedPagesDelta)
}

func TestInventoryEmptyWithExpectedDevicesIsCollectionFailure(t *testing.T) {
	for _, tc := range []struct {
		name string
		ids  []int
		want bool
	}{
		{"zero devices against spec 8", nil, false},
		{"eight devices against spec 8", []int{0, 1, 2, 3, 4, 5, 6, 7}, true},
		{"seven devices against spec 8", []int{0, 1, 2, 3, 4, 5, 6}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &dcmi.Mock{IDs: tc.ids, HealthByID: map[int]uint32{}}
			got, err := New(m, fakeSysfs{count: 8}, &config.AscendSpec{DeviceCount: 8}).Collect(context.Background())
			require.NoError(t, err)
			require.Equal(t, tc.want, got.Collection["inventory"].Success)
		})
	}
}

func TestZeroDevicesEndToEndReportsCollectionFailedNotPass(t *testing.T) {
	// DCMI enumerates nothing while sysfs shows all 8 cards: the snapshot must
	// carry a failed inventory so collect turns Critical, and device_lost must
	// not claim a dropped card.
	m := &dcmi.Mock{IDs: nil}
	got, err := New(m, fakeSysfs{count: 8}, &config.AscendSpec{DeviceCount: 8}).Collect(context.Background())
	require.NoError(t, err)
	require.False(t, got.Collection["inventory"].Success)
	require.False(t, got.DeviceLostEvidence)
	require.Contains(t, got.Collection["inventory"].Error, "0 of 8")
}

type countingDCMI struct {
	*dcmi.Mock
	mu            sync.Mutex
	listCalls     int
	healthCalls   int
	hbmCalls      int
	versionsCalls int
	eccCalls      int
}

func (d *countingDCMI) DeviceList() ([]int, error) {
	d.mu.Lock()
	d.listCalls++
	d.mu.Unlock()
	return d.Mock.DeviceList()
}
func (d *countingDCMI) Health(id int) (uint32, error) {
	d.mu.Lock()
	d.healthCalls++
	d.mu.Unlock()
	return d.Mock.Health(id)
}
func (d *countingDCMI) HBM(id int) (dcmi.HBMInfo, error) {
	d.mu.Lock()
	d.hbmCalls++
	d.mu.Unlock()
	return d.Mock.HBM(id)
}
func (d *countingDCMI) Versions() (dcmi.Versions, error) {
	d.mu.Lock()
	d.versionsCalls++
	d.mu.Unlock()
	return d.Mock.Versions()
}
func (d *countingDCMI) ECC(id int) (dcmi.ECCInfo, error) {
	d.mu.Lock()
	d.eccCalls++
	d.mu.Unlock()
	return d.Mock.ECC(id)
}
func (d *countingDCMI) calls() (list, health, hbm, versions, ecc int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.listCalls, d.healthCalls, d.hbmCalls, d.versionsCalls, d.eccCalls
}

func TestResampleOnlyReadsECCAndComputesDelta(t *testing.T) {
	mock := &dcmi.Mock{IDs: []int{0}, HealthByID: map[int]uint32{0: 0}, ECCByID: map[int]dcmi.ECCInfo{0: {Enabled: true, TotalDoubleBit: 0}}}
	d := &countingDCMI{Mock: mock}
	c := New(d, nil, &config.AscendSpec{DeviceCount: 1})
	first, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.True(t, first.ECCDelta[0].Baseline)

	mock.ECCByID[0] = dcmi.ECCInfo{Enabled: true, TotalDoubleBit: 2}
	second, err := c.Resample(context.Background())
	require.NoError(t, err)
	list, health, hbm, versions, ecc := d.calls()
	require.Equal(t, 1, list)
	require.Equal(t, 1, health)
	require.Equal(t, 1, hbm)
	require.Equal(t, 1, versions)
	require.Equal(t, 2, ecc)
	require.False(t, second.ECCDelta[0].Baseline)
	require.EqualValues(t, 2, second.ECCDelta[0].TotalDoubleBitDelta)
	require.Len(t, second.Devices, 1)
	require.NotNil(t, second.Devices[0].ECC)
	require.False(t, second.Time.Before(first.Time))
}

func TestResampleKeepsPreviousECCDeltaAndTimeWhenECCReadFails(t *testing.T) {
	mock := &dcmi.Mock{IDs: []int{0}, HealthByID: map[int]uint32{0: 0}, ECCByID: map[int]dcmi.ECCInfo{0: {Enabled: true, TotalDoubleBit: 3}}}
	c := New(mock, nil, &config.AscendSpec{DeviceCount: 1})
	first, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.Len(t, first.ECCDelta, 1)

	mock.Errors = map[string]error{"ecc:0": errors.New("ecc unavailable")}
	second, err := c.Resample(context.Background())
	require.NoError(t, err)
	require.Len(t, second.ECCDelta, 1)
	require.Equal(t, first.ECCDelta[0], second.ECCDelta[0])
	// Nothing was re-read, so the snapshot must not look fresher than its data.
	require.Equal(t, first.Time, second.Time)
}

func TestResampleAdvancesTimeWhenAnyECCSucceeds(t *testing.T) {
	mock := &dcmi.Mock{IDs: []int{0}, HealthByID: map[int]uint32{0: 0}, ECCByID: map[int]dcmi.ECCInfo{0: {Enabled: true, TotalDoubleBit: 3}}}
	c := New(mock, nil, &config.AscendSpec{DeviceCount: 1})
	first, err := c.Collect(context.Background())
	require.NoError(t, err)

	mock.ECCByID[0] = dcmi.ECCInfo{Enabled: true, TotalDoubleBit: 4}
	second, err := c.Resample(context.Background())
	require.NoError(t, err)
	require.True(t, second.Time.After(first.Time))
}

func TestResampleAfterFailedResampleKeepsBaseline(t *testing.T) {
	mock := &dcmi.Mock{IDs: []int{0}, HealthByID: map[int]uint32{0: 0}, ECCByID: map[int]dcmi.ECCInfo{0: {Enabled: true, TotalDoubleBit: 0}}}
	c := New(mock, nil, &config.AscendSpec{DeviceCount: 1})
	_, err := c.Collect(context.Background())
	require.NoError(t, err)
	mock.ECCByID[0] = dcmi.ECCInfo{Enabled: true, TotalDoubleBit: 5}
	r1, err := c.Resample(context.Background())
	require.NoError(t, err)
	require.EqualValues(t, 5, r1.ECCDelta[0].TotalDoubleBitDelta)

	// A failed resample keeps the delta entry from the last snapshot (the first
	// Collect's baseline) and does not disturb the stored ECC baseline.
	mock.Errors = map[string]error{"ecc:0": errors.New("ecc unavailable")}
	r2, err := c.Resample(context.Background())
	require.NoError(t, err)
	require.True(t, r2.ECCDelta[0].Baseline)
	require.EqualValues(t, 0, r2.ECCDelta[0].TotalDoubleBitDelta)

	// Next successful resample still diffs against the last successful sample
	// (5 -> 12 gives 7, not 12 and not 0).
	mock.Errors = nil
	mock.ECCByID[0] = dcmi.ECCInfo{Enabled: true, TotalDoubleBit: 12}
	r3, err := c.Resample(context.Background())
	require.NoError(t, err)
	require.EqualValues(t, 7, r3.ECCDelta[0].TotalDoubleBitDelta)
}

func TestResampleCancelledContextReturnsFirstSnapshot(t *testing.T) {
	mock := &dcmi.Mock{IDs: []int{0}, HealthByID: map[int]uint32{0: 0}, ECCByID: map[int]dcmi.ECCInfo{0: {Enabled: true}}}
	d := &countingDCMI{Mock: mock}
	c := New(d, nil, &config.AscendSpec{DeviceCount: 1})
	first, err := c.Collect(context.Background())
	require.NoError(t, err)

	mock.ECCByID[0] = dcmi.ECCInfo{Enabled: true, TotalDoubleBit: 1}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	second, err := c.Resample(ctx)
	require.NoError(t, err)
	_, _, _, _, ecc := d.calls()
	require.Equal(t, 1, ecc)
	require.Equal(t, first.ECCDelta, second.ECCDelta)
}

func TestResampleWhenInFlightReturnsUnchangedSnapshot(t *testing.T) {
	mock := &dcmi.Mock{IDs: []int{0}, HealthByID: map[int]uint32{0: 0}}
	c := New(mock, nil, &config.AscendSpec{DeviceCount: 1})
	first, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.Equal(t, 0, first.StaleRounds)
	c.mu.Lock()
	c.inFlight = true
	c.mu.Unlock()
	got, err := c.Resample(context.Background())
	require.NoError(t, err)
	require.False(t, got.Stale)
	require.Equal(t, 0, got.StaleRounds)
	c.mu.Lock()
	require.Equal(t, 0, c.staleRounds)
	c.inFlight = false
	c.mu.Unlock()
	fresh, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.False(t, fresh.Stale)
	require.Equal(t, 0, fresh.StaleRounds)
}

func TestResampleWithoutBaselineReturnsError(t *testing.T) {
	mock := &dcmi.Mock{IDs: []int{0}, HealthByID: map[int]uint32{0: 0}}
	c := New(mock, nil, &config.AscendSpec{DeviceCount: 1})
	got, err := c.Resample(context.Background())
	require.Error(t, err)
	require.Nil(t, got)
	require.Contains(t, err.Error(), "no baseline snapshot")
	// The in-flight guard must not mask the missing baseline either.
	c.mu.Lock()
	c.inFlight = true
	c.mu.Unlock()
	got, err = c.Resample(context.Background())
	require.Error(t, err)
	require.Nil(t, got)
	require.Contains(t, err.Error(), "no baseline snapshot")
}

type paddedVersionDCMI struct{ *dcmi.Mock }

func (p paddedVersionDCMI) Versions() (dcmi.Versions, error) {
	return dcmi.Versions{DCMI: "25.0.rc1.5\x00\x00", Driver: "25.1.rc3.2\x00\x00"}, nil
}

func TestCollectorTrimsVersionStrings(t *testing.T) {
	m := paddedVersionDCMI{Mock: &dcmi.Mock{IDs: []int{0}, HealthByID: map[int]uint32{0: 0}, ComponentVersionsByID: map[int]string{0: "9.2.0.105.200\x00"}}}
	got, err := New(m, nil, &config.AscendSpec{DeviceCount: 1}).Collect(context.Background())
	require.NoError(t, err)
	require.Equal(t, "25.0.rc1.5", got.DCMIVersion)
	require.Equal(t, "25.1.rc3.2", got.DriverVersion)
	require.NotNil(t, got.Firmware)
	require.Equal(t, "9.2.0.105.200", *got.Firmware)
}

func TestCollectorDoesNotClaimDeviceLostWhenSysfsUnreadable(t *testing.T) {
	m := &dcmi.Mock{IDs: []int{0, 1, 2, 3, 4, 5, 6}, HealthByID: map[int]uint32{}}
	got, err := New(m, fakeSysfs{err: errors.New("no devdrv-class")}, &config.AscendSpec{DeviceCount: 8}).Collect(context.Background())
	require.NoError(t, err)
	require.False(t, got.DeviceLostEvidence, "unreadable sysfs must not count as evidence of a dropped card")

	got, err = New(m, fakeSysfs{count: 7}, &config.AscendSpec{DeviceCount: 8}).Collect(context.Background())
	require.NoError(t, err)
	require.True(t, got.DeviceLostEvidence)
}

func TestComponentVersionReadOnFirstEnumeratedDevice(t *testing.T) {
	t.Run("uses first device id, not hardcoded zero", func(t *testing.T) {
		// Device 0 does not exist in this enumeration: reading device 0 (as the
		// old code did) must not be what succeeds here.
		m := &dcmi.Mock{IDs: []int{3, 5}, HealthByID: map[int]uint32{3: 0, 5: 0}, ComponentVersionsByID: map[int]string{3: "9.2.0.105.200"}, Errors: map[string]error{"component_version:0": errors.New("card 0 gone")}}
		got, err := New(m, nil, &config.AscendSpec{DeviceCount: 2}).Collect(context.Background())
		require.NoError(t, err)
		require.NotNil(t, got.Firmware)
		require.Equal(t, "9.2.0.105.200", *got.Firmware)
		require.Empty(t, got.VersionErrors)
	})
	t.Run("no devices skips firmware read without version error", func(t *testing.T) {
		m := &dcmi.Mock{IDs: nil, Errors: map[string]error{"component_version:0": errors.New("would fail on 0")}}
		got, err := New(m, nil, &config.AscendSpec{DeviceCount: 8}).Collect(context.Background())
		require.NoError(t, err)
		require.Nil(t, got.Firmware)
		require.Empty(t, got.VersionErrors)
		require.False(t, got.Collection["inventory"].Success)
	})
}

func TestClonePreservesECCDeltaAndVersionErrors(t *testing.T) {
	in := &Snapshot{
		ECCDelta:      []ECCDelta{{Device: 1, TotalDoubleBitDelta: 2}},
		VersionErrors: []FieldError{{Field: "firmware_version", Error: "imu unavailable"}},
		Collection:    map[string]CollectionState{"inventory": {Success: true}},
	}
	out := clone(in)
	out.ECCDelta[0].TotalDoubleBitDelta = 99
	out.VersionErrors[0].Error = "mutated"
	out.Collection["inventory"] = CollectionState{Success: false}
	require.EqualValues(t, 2, in.ECCDelta[0].TotalDoubleBitDelta)
	require.Equal(t, "imu unavailable", in.VersionErrors[0].Error)
	require.True(t, in.Collection["inventory"].Success)
}

func TestConcurrentCollectRunsOneCollection(t *testing.T) {
	slow := &blockingDCMI{Mock: &dcmi.Mock{IDs: []int{0}, HealthByID: map[int]uint32{0: 0}}, entered: make(chan struct{}, 1), release: make(chan struct{})}
	c := New(slow, nil, &config.AscendSpec{DeviceCount: 1})
	// Prime last so the concurrent caller can return a stale snapshot instead
	// of an in-flight error.
	_, err := c.Collect(context.Background())
	require.NoError(t, err)

	before := slow.listCalls.Load()
	slow.block.Store(true)
	realDone := make(chan *Snapshot, 1)
	realErr := make(chan error, 1)
	go func() {
		snap, err := c.Collect(context.Background())
		realErr <- err
		realDone <- snap
	}()
	<-slow.entered

	// While the first collection is blocked inside DCMI, a second caller must
	// get the last snapshot marked stale without running DCMI at all.
	stale, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.True(t, stale.Stale)
	require.Equal(t, 1, stale.StaleRounds)

	close(slow.release)
	fresh := <-realDone
	require.NoError(t, <-realErr)
	require.NotNil(t, fresh)
	require.False(t, fresh.Stale)
	require.EqualValues(t, 1, slow.listCalls.Load()-before, "only one real DeviceList call")
}

type blockingDCMI struct {
	*dcmi.Mock
	block     atomic.Bool
	entered   chan struct{}
	release   chan struct{}
	once      sync.Once
	listCalls atomic.Int32
}

func (b *blockingDCMI) DeviceList() ([]int, error) {
	b.listCalls.Add(1)
	if b.block.Load() {
		b.once.Do(func() {
			b.entered <- struct{}{}
			<-b.release
		})
	}
	return b.Mock.DeviceList()
}

type multiUtilCountingDCMI struct {
	*dcmi.Mock
	mu    sync.Mutex
	calls int
}

func (d *multiUtilCountingDCMI) MultiUtil(id int) (dcmi.UtilizationInfo, error) {
	d.mu.Lock()
	d.calls++
	d.mu.Unlock()
	return d.Mock.MultiUtil(id)
}
func (d *multiUtilCountingDCMI) utilCalls() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.calls
}

func TestCollectorReadsUtilizationAndRecordsFieldError(t *testing.T) {
	m := &dcmi.Mock{
		IDs:           []int{0, 1},
		MultiUtilByID: map[int]dcmi.UtilizationInfo{0: {AIC: 51, AIV: 52, AICore: 53, NPU: 54}},
		Errors:        map[string]error{"multi_util:1": errors.New("multi util unavailable")},
	}
	got, err := New(m, nil, &config.AscendSpec{DeviceCount: 2}).Collect(context.Background())
	require.NoError(t, err)
	require.NotNil(t, got.Devices[0].Utilization)
	require.Equal(t, dcmiUtil{AIC: 51, AIV: 52, AICore: 53, NPU: 54}, *got.Devices[0].Utilization)
	require.Nil(t, got.Devices[1].Utilization)
	require.Len(t, got.Devices[1].Errors, 1)
	require.Equal(t, "utilization", got.Devices[1].Errors[0].Field)
	require.True(t, got.Collection["telemetry"].Success)
}

func TestUtilizationFailureNeverFailsTelemetry(t *testing.T) {
	m := &dcmi.Mock{
		IDs:    []int{0, 1},
		Errors: map[string]error{"multi_util:0": errors.New("boom"), "multi_util:1": errors.New("boom")},
	}
	got, err := New(m, nil, &config.AscendSpec{DeviceCount: 2}).Collect(context.Background())
	require.NoError(t, err)
	require.True(t, got.Collection["telemetry"].Success)
	require.Equal(t, 2, countFieldErrors(got.Devices, "utilization"))
}

func TestResampleDoesNotReReadUtilization(t *testing.T) {
	d := &multiUtilCountingDCMI{Mock: &dcmi.Mock{IDs: []int{0}, HealthByID: map[int]uint32{0: 0}, MultiUtilByID: map[int]dcmi.UtilizationInfo{0: {AIC: 10}}}}
	c := New(d, nil, &config.AscendSpec{DeviceCount: 1})
	first, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.Equal(t, 1, d.utilCalls())
	second, err := c.Resample(context.Background())
	require.NoError(t, err)
	require.Equal(t, 1, d.utilCalls(), "Resample must not re-read utilization")
	require.Equal(t, first.Devices[0].Utilization, second.Devices[0].Utilization)
}

func TestCollectionStateRecordsPartialFailures(t *testing.T) {
	// One of two devices fails its health and ECC read: the source stays
	// successful (all-fail rule) but marks the partial failure and count.
	m := &dcmi.Mock{
		IDs:        []int{0, 1},
		HealthByID: map[int]uint32{0: 0, 1: 0},
		ECCByID:    map[int]dcmi.ECCInfo{0: {Enabled: true}},
		Errors:     map[string]error{"health:1": errors.New("health boom"), "ecc:1": errors.New("ecc boom")},
	}
	got, err := New(m, nil, &config.AscendSpec{DeviceCount: 2}).Collect(context.Background())
	require.NoError(t, err)
	health := got.Collection["health"]
	require.True(t, health.Success)
	require.True(t, health.Partial)
	require.Equal(t, 1, health.PartialErrors)
	require.Empty(t, health.Error)
	require.False(t, health.LastSuccess.IsZero())
	ecc := got.Collection["ecc"]
	require.True(t, ecc.Success)
	require.True(t, ecc.Partial)
	require.Equal(t, 1, ecc.PartialErrors)
	// A group without failures is not partial.
	require.False(t, got.Collection["fault"].Partial)
	require.Equal(t, 0, got.Collection["fault"].PartialErrors)

	// All devices failing leaves the failed state and no partial flag.
	all := &dcmi.Mock{IDs: []int{0, 1}, HealthByID: map[int]uint32{}, Errors: map[string]error{"health:0": errors.New("boom"), "health:1": errors.New("boom")}}
	got, err = New(all, nil, &config.AscendSpec{DeviceCount: 2}).Collect(context.Background())
	require.NoError(t, err)
	require.False(t, got.Collection["health"].Success)
	require.False(t, got.Collection["health"].Partial)
	require.Equal(t, 0, got.Collection["health"].PartialErrors)
	require.Contains(t, got.Collection["health"].Error, "2/2")
}

func TestTelemetryPartialFailure(t *testing.T) {
	m := &dcmi.Mock{IDs: []int{0, 1}, HealthByID: map[int]uint32{0: 0, 1: 0}, Errors: map[string]error{"hbm:1": errors.New("hbm boom")}}
	got, err := New(m, nil, &config.AscendSpec{DeviceCount: 2}).Collect(context.Background())
	require.NoError(t, err)
	require.True(t, got.Collection["telemetry"].Success)
	require.True(t, got.Collection["telemetry"].Partial)
	require.Equal(t, 1, got.Collection["telemetry"].PartialErrors)
}

type driverHealthCountingDCMI struct {
	*dcmi.Mock
	mu    sync.Mutex
	calls int
}

func (d *driverHealthCountingDCMI) DriverHealth() (uint32, error) {
	d.mu.Lock()
	d.calls++
	d.mu.Unlock()
	return d.Mock.DriverHealth()
}
func (d *driverHealthCountingDCMI) count() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.calls
}

func TestCollectorReadsDriverHealthOncePerRound(t *testing.T) {
	m := &driverHealthCountingDCMI{Mock: &dcmi.Mock{IDs: []int{0, 1}, DriverHealthValue: 3}}
	c := New(m, nil, &config.AscendSpec{DeviceCount: 2})
	got, err := c.Collect(context.Background())
	require.NoError(t, err)
	require.Equal(t, 1, m.count())
	require.NotNil(t, got.DriverHealth)
	require.Equal(t, uint32(3), *got.DriverHealth)
	for source, state := range got.Collection {
		require.True(t, state.Success, source)
	}

	// A failed DriverHealth read leaves the field nil and does not fail any
	// collection source (report-only).
	m.Mock.Errors = map[string]error{"driver_health": errors.New("driver health unavailable")}
	got, err = c.Collect(context.Background())
	require.NoError(t, err)
	require.Nil(t, got.DriverHealth)
	for source, state := range got.Collection {
		require.True(t, state.Success, source)
	}
}
