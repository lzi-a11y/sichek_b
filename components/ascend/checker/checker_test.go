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
package checker

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"fmt"

	"github.com/scitix/sichek/components/ascend/collector"
	"github.com/scitix/sichek/components/ascend/config"
	"github.com/scitix/sichek/components/common"
	"github.com/scitix/sichek/consts"
	"github.com/scitix/sichek/pkg/ascend/dcmi"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

func TestDeviceLostRequiresBothSources(t *testing.T) {
	checker := NewDeviceLostChecker(&config.AscendSpec{DeviceCount: 8}, func(*collector.Snapshot) (int, error) { return 7, nil })
	got, err := checker.Check(context.Background(), &collector.Snapshot{DeviceCount: 7, ExpectedCount: 8, DeviceLostEvidence: true})
	require.NoError(t, err)
	require.Equal(t, consts.StatusAbnormal, got.Status)
	require.Equal(t, consts.LevelCritical, got.Level, "design §6.1: device_lost is Critical")
}
func TestFaultCheckerUsesHighestLevel(t *testing.T) {
	checker := NewFaultCodeChecker(nil)
	got, err := checker.Check(context.Background(), &collector.Snapshot{Devices: []collector.DeviceSnapshot{{ID: 0, Health: 2, FaultCodes: []collector.FaultCode{{Code: 0x40F84E00}}}}})
	require.NoError(t, err)
	require.Equal(t, consts.StatusAbnormal, got.Status)
	require.Equal(t, consts.LevelFatal, got.Level)
}

func TestDeviceLostRequiresBothSourcesIsCritical(t *testing.T) {
	checker := NewDeviceLostChecker(&config.AscendSpec{DeviceCount: 8}, func(*collector.Snapshot) (int, error) { return 0, nil })
	got, err := checker.Check(context.Background(), &collector.Snapshot{DeviceCount: 0, ExpectedCount: 8})
	require.NoError(t, err)
	require.Equal(t, consts.StatusAbnormal, got.Status)
	require.Equal(t, consts.LevelCritical, got.Level, "design §6.1: device_lost is Critical")
	require.Equal(t, "NPUDeviceLost", got.ErrorName)
}

func TestDeviceLostReportsCollectionFailedWhenSysfsShowsAllCards(t *testing.T) {
	checker := NewDeviceLostChecker(&config.AscendSpec{DeviceCount: 8}, func(*collector.Snapshot) (int, error) { return 8, nil })
	got, err := checker.Check(context.Background(), &collector.Snapshot{DeviceCount: 0, ExpectedCount: 8})
	require.NoError(t, err)
	require.Equal(t, consts.StatusAbnormal, got.Status)
	require.Equal(t, consts.LevelCritical, got.Level)
	require.Equal(t, "NPUCollectionFailed", got.ErrorName)
	require.Contains(t, got.Detail, "sysfs shows 8")
}

func TestDeviceLostUnverifiableIsCollectionFailedCritical(t *testing.T) {
	checker := NewDeviceLostChecker(&config.AscendSpec{DeviceCount: 8}, nil)
	got, err := checker.Check(context.Background(), &collector.Snapshot{DeviceCount: 0, ExpectedCount: 8})
	require.NoError(t, err)
	require.Equal(t, consts.StatusAbnormal, got.Status)
	require.Equal(t, consts.LevelCritical, got.Level)
	require.Equal(t, "NPUCollectionFailed", got.ErrorName)
	require.Contains(t, got.Detail, "sysfs could not be verified")
}

func TestHealthMinus8012BecomesFatalFaultCode(t *testing.T) {
	// Collector turns DCMI -8012 into 0x40F84E00; the fault_code checker must be Fatal.
	m := &dcmi.Mock{IDs: []int{0}, Errors: map[string]error{"health:0": &dcmi.Error{Op: "health", Code: -8012}}}
	col := collector.New(m, nil, &config.AscendSpec{DeviceCount: 1})
	snap, err := col.Collect(context.Background())
	require.NoError(t, err)
	require.False(t, snap.Devices[0].HealthOK)
	var noReady bool
	for _, fc := range snap.Devices[0].FaultCodes {
		if fc.Code == 0x40F84E00 {
			noReady = true
		}
	}
	require.True(t, noReady, "expected 0x40F84E00 fault code from -8012")
	got, err := NewFaultCodeChecker(nil).Check(context.Background(), snap)
	require.NoError(t, err)
	require.Equal(t, consts.StatusAbnormal, got.Status)
	require.Equal(t, consts.LevelFatal, got.Level)
}

func TestCollectCheckerCriticalWhenAllHealthReadsFail(t *testing.T) {
	// Exercise the real collector: every device's health read fails, so the
	// snapshot's Collection["health"] is the failed group and collect turns
	// Critical from that entry alone.
	m := &dcmi.Mock{IDs: []int{0, 1}, HealthByID: map[int]uint32{}, Errors: map[string]error{"health:0": errors.New("boom"), "health:1": errors.New("boom")}}
	snap, err := collector.New(m, nil, &config.AscendSpec{DeviceCount: 2}).Collect(context.Background())
	require.NoError(t, err)
	require.False(t, snap.Collection["health"].Success)
	got, err := (&collectChecker{}).Check(context.Background(), snap)
	require.NoError(t, err)
	require.Equal(t, consts.StatusAbnormal, got.Status)
	require.Equal(t, consts.LevelCritical, got.Level)
	require.Equal(t, "NPUCollectionFailed", got.ErrorName)
	require.Contains(t, got.Detail, "health read failed on 2/2 devices")
}

func TestFaultCodeCheckerRespectsHealthOKGate(t *testing.T) {
	t.Run("unread health value is not judged", func(t *testing.T) {
		got, err := NewFaultCodeChecker(nil).Check(context.Background(), &collector.Snapshot{
			Devices: []collector.DeviceSnapshot{{ID: 0, Health: 3, HealthOK: false, Errors: []collector.FieldError{{Field: "health", Error: "health failed with DCMI code -1"}}}},
		})
		require.NoError(t, err)
		require.Equal(t, consts.StatusNormal, got.Status)
		require.Equal(t, consts.LevelInfo, got.Level)
	})
	t.Run("health read failure with -8012 yields dropped-card fault code", func(t *testing.T) {
		m := &dcmi.Mock{IDs: []int{0}, Errors: map[string]error{"health:0": &dcmi.Error{Op: "health", Code: -8012}}}
		snap, err := collector.New(m, nil, &config.AscendSpec{DeviceCount: 1}).Collect(context.Background())
		require.NoError(t, err)
		got, err := NewFaultCodeChecker(nil).Check(context.Background(), snap)
		require.NoError(t, err)
		require.Equal(t, consts.StatusAbnormal, got.Status)
		require.Equal(t, consts.LevelFatal, got.Level)
		require.Contains(t, got.Detail, "0x40F84E00")
	})
}

func TestCollectCheckerIgnoresSingleDeviceHealthFailure(t *testing.T) {
	got, err := (&collectChecker{}).Check(context.Background(), &collector.Snapshot{
		Devices:    []collector.DeviceSnapshot{{ID: 0, HealthOK: true}, {ID: 1, HealthOK: false, Errors: []collector.FieldError{{Field: "health", Error: "boom"}}}},
		Collection: map[string]collector.CollectionState{"inventory": {Success: true}, "health": {Success: true}, "fault": {Success: true}, "ecc": {Success: true}, "telemetry": {Success: true}},
	})
	require.NoError(t, err)
	require.Equal(t, consts.StatusNormal, got.Status)
}

func TestCollectCheckerStaleTolerance(t *testing.T) {
	for _, tc := range []struct {
		name   string
		rounds int
		want   string
		detail string
	}{
		{"first stale round is normal", 1, consts.StatusNormal, "stale for 1 rounds"},
		{"third stale round is normal", 3, consts.StatusNormal, "stale for 3 rounds"},
		{"fourth stale round is critical", 4, consts.StatusAbnormal, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := (&collectChecker{}).Check(context.Background(), &collector.Snapshot{
				Stale: true, StaleRounds: tc.rounds,
				Collection: map[string]collector.CollectionState{"inventory": {Success: true}},
			})
			require.NoError(t, err)
			require.Equal(t, tc.want, got.Status)
			if tc.detail != "" {
				require.Equal(t, tc.detail, got.Detail)
			} else {
				require.Equal(t, consts.LevelCritical, got.Level)
			}
		})
	}
}

func TestHBMEccBaselineThenDoubleBitCritical(t *testing.T) {
	m := &dcmi.Mock{IDs: []int{0}, ECCByID: map[int]dcmi.ECCInfo{0: {Enabled: true, TotalSingleBit: 1, TotalDoubleBit: 0}}}
	col := collector.New(m, nil, &config.AscendSpec{DeviceCount: 1})
	snap, err := col.Collect(context.Background())
	require.NoError(t, err)
	require.Len(t, snap.ECCDelta, 1)
	require.True(t, snap.ECCDelta[0].Baseline)
	got, err := (&hbmECCChecker{spec: &config.AscendSpec{}}).Check(context.Background(), snap)
	require.NoError(t, err)
	require.Equal(t, consts.StatusNormal, got.Status)

	m.ECCByID[0] = dcmi.ECCInfo{Enabled: true, TotalSingleBit: 1, TotalDoubleBit: 2, DoubleBitIsolatedPages: 1}
	snap, err = col.Collect(context.Background())
	require.NoError(t, err)
	require.False(t, snap.ECCDelta[0].Baseline)
	require.EqualValues(t, 2, snap.ECCDelta[0].TotalDoubleBitDelta)
	got, err = (&hbmECCChecker{spec: &config.AscendSpec{}}).Check(context.Background(), snap)
	require.NoError(t, err)
	require.Equal(t, consts.StatusAbnormal, got.Status)
	require.Equal(t, consts.LevelCritical, got.Level)
	require.Equal(t, "NPUHBMECCError", got.ErrorName)
}

func TestHBMEccSingleBitDeltaWarning(t *testing.T) {
	got, err := (&hbmECCChecker{spec: &config.AscendSpec{HBMECC: config.HBMECCTestSpec{SingleBitDeltaPerInterval: 1}}}).Check(context.Background(), &collector.Snapshot{
		ECCDelta: []collector.ECCDelta{{Device: 2, TotalSingleBitDelta: 3}},
	})
	require.NoError(t, err)
	require.Equal(t, consts.StatusAbnormal, got.Status)
	require.Equal(t, consts.LevelWarning, got.Level)
	require.Equal(t, "2", got.Device)
}

func TestCompareAscendVersion(t *testing.T) {
	for _, tc := range []struct {
		have, want string
		wantCmp    int
		wantErr    bool
	}{
		{"25.1.rc3.2", "25.1.rc4.1", -1, false},
		{"25.1.rc3.2", "25.1.rc3.2", 0, false},
		{"25.1.rc4.0", "25.1.rc3.2", 1, false},
		{"25.1.rc3.2", "25.1.15.0", -1, false},
		{"9.2.0.105.200", "9.2.0.105.200", 0, false},
		{"9.2.0.105.199", "9.2.0.105.200", -1, false},
		{"25.1.alpha1.0", "25.1.beta1.0", -1, false},
		{"25.1.dev1.0", "25.1.alpha1.0", -1, false},
		{"25.1.beta1.0", "25.1.rc1.0", -1, false},
		{"25.1.rc1.0", "25.1.0.0", -1, false},
		{"25.1.0.0", "25.1.beta9.0", 1, false},
		{"25.1", "25.1.0", 0, false},
		{"25.1", "25.1.0.0", 0, false},
		{"25.1.rc3", "25.1.rc3.2", -1, false},
		{"25.1.rc3.2", "25.1.rc3", 1, false},
		{"25.1.rc3.2", "25.1.rc3.10", -1, false},
		{"25.1.rc4.1", "25.1.0", -1, false},
		{"25.1.alpha9", "25.1.beta1", -1, false},
		{"not-a-version", "25.1.rc3.2", 0, true},
		{"", "25.1.rc3.2", 0, true},
		{"25.1.zzz3.2", "25.1.rc3.2", 0, true},
	} {
		t.Run(tc.have+"_vs_"+tc.want, func(t *testing.T) {
			got, err := compareAscendVersion(tc.have, tc.want)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantCmp, got)
		})
	}
}

func TestSoftwareCheckerVersionResults(t *testing.T) {
	fw := "9.2.0.105.200"
	spec := &config.AscendSpec{DriverVersion: ">=25.1.rc3.2", FirmwareVersion: ">=9.2.0.105.200"}
	for _, tc := range []struct {
		name     string
		snapshot *collector.Snapshot
		want     string
		level    string
	}{
		{"driver below spec", &collector.Snapshot{DriverVersion: "25.1.rc3.1", Firmware: &fw}, consts.StatusAbnormal, consts.LevelWarning},
		{"ok driver and firmware", &collector.Snapshot{DriverVersion: "25.1.rc3.2", Firmware: &fw}, consts.StatusNormal, consts.LevelInfo},
		{"unparsable driver", &collector.Snapshot{DriverVersion: "garbage!!", Firmware: &fw}, consts.StatusAbnormal, consts.LevelWarning},
		{"missing driver unreadable", &collector.Snapshot{VersionErrors: []collector.FieldError{{Field: "driver_version", Error: "dcmi_version failed with DCMI code -1"}}, Firmware: &fw}, consts.StatusAbnormal, consts.LevelWarning},
		{"missing firmware unreadable", &collector.Snapshot{DriverVersion: "25.1.rc3.2", VersionErrors: []collector.FieldError{{Field: "firmware_version", Error: "component_version failed with DCMI code -1"}}}, consts.StatusAbnormal, consts.LevelWarning},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := (&softwareChecker{spec: spec}).Check(context.Background(), tc.snapshot)
			require.NoError(t, err)
			require.Equal(t, tc.want, got.Status)
			require.Equal(t, tc.level, got.Level)
			require.Equal(t, "NPUSoftwareVersionLow", got.ErrorName)
			if tc.want != consts.StatusNormal {
				require.NotEmpty(t, got.Detail)
			}
		})
	}
}

func TestSoftwareCheckerUnreadableOnlyWarnsWhenBaselineConfigured(t *testing.T) {
	fw := "9.2.0.105.200"
	t.Run("unconfigured baseline is observe-only", func(t *testing.T) {
		got, err := (&softwareChecker{spec: &config.AscendSpec{}}).Check(context.Background(), &collector.Snapshot{
			VersionErrors: []collector.FieldError{{Field: "driver_version", Error: "dcmi_version failed with DCMI code -8255"}, {Field: "firmware_version", Error: "component_version failed with DCMI code -8255"}},
		})
		require.NoError(t, err)
		require.Equal(t, consts.StatusNormal, got.Status)
		require.Equal(t, consts.LevelInfo, got.Level)
		require.Contains(t, got.Detail, "unreadable")
		require.NotContains(t, got.Detail, "lower than spec")
	})
	t.Run("configured driver baseline still warns when unreadable", func(t *testing.T) {
		got, err := (&softwareChecker{spec: &config.AscendSpec{DriverVersion: ">=25.1.rc3.2", FirmwareVersion: ">=9.2.0.105.200"}}).Check(context.Background(), &collector.Snapshot{
			Firmware:      &fw,
			VersionErrors: []collector.FieldError{{Field: "driver_version", Error: "dcmi_version failed with DCMI code -8255"}},
		})
		require.NoError(t, err)
		require.Equal(t, consts.StatusAbnormal, got.Status)
		require.Equal(t, consts.LevelWarning, got.Level)
	})
	t.Run("unreadable firmware with no firmware baseline stays normal", func(t *testing.T) {
		got, err := (&softwareChecker{spec: &config.AscendSpec{DriverVersion: ">=25.1.rc3.2"}}).Check(context.Background(), &collector.Snapshot{DriverVersion: "25.1.rc3.2"})
		require.NoError(t, err)
		require.Equal(t, consts.StatusNormal, got.Status)
	})
}

func TestSoftwareCheckerSpecOperatorErrorDoesNotWarnNode(t *testing.T) {
	fw := "9.2.0.105.200"
	for _, specVal := range []string{"<25.1.rc3.2", "==25.1.rc3.2", ">25.1.rc3.2", "!25.1.rc3.2", "*", "~25.1.rc3.2"} {
		t.Run(specVal, func(t *testing.T) {
			got, err := (&softwareChecker{spec: &config.AscendSpec{DriverVersion: specVal, FirmwareVersion: ">=9.2.0.105.200"}}).Check(context.Background(), &collector.Snapshot{DriverVersion: "25.1.rc3.2", Firmware: &fw})
			require.NoError(t, err)
			require.Equal(t, consts.StatusNormal, got.Status)
			require.Equal(t, consts.LevelInfo, got.Level)
			require.Equal(t, specVal+",>=9.2.0.105.200", got.Spec)
			require.Equal(t, "25.1.rc3.2,"+fw, got.Curr)
			require.Contains(t, got.Detail, "not comparable")
		})
	}
	t.Run("spec with no versions at all has empty spec field", func(t *testing.T) {
		got, err := (&softwareChecker{spec: &config.AscendSpec{}}).Check(context.Background(), &collector.Snapshot{DriverVersion: "25.1.rc3.2", Firmware: &fw})
		require.NoError(t, err)
		require.Equal(t, "", got.Spec)
	})
}

func TestSoftwareCheckerMalformedSpecBodyDoesNotWarnNode(t *testing.T) {
	fw := "9.2.0.105.200"
	for _, specVal := range []string{
		">=25.1.rc3.2.B031",
		">=25.1.rc3.2-20250101",
		">=25..1",
		">=.1",
		">=25.1.rc3,2",
	} {
		t.Run(specVal, func(t *testing.T) {
			got, err := (&softwareChecker{spec: &config.AscendSpec{DriverVersion: specVal, FirmwareVersion: ">=9.2.0.105.200"}}).Check(context.Background(), &collector.Snapshot{DriverVersion: "25.1.rc3.2", Firmware: &fw})
			require.NoError(t, err)
			require.Equal(t, consts.StatusNormal, got.Status, "a malformed spec body is a config error, not a node issue")
			require.Equal(t, consts.LevelInfo, got.Level)
			require.Equal(t, specVal+",>=9.2.0.105.200", got.Spec)
			require.Equal(t, "25.1.rc3.2,"+fw, got.Curr)
			require.Contains(t, got.Detail, "not comparable")
		})
	}
	for _, specVal := range []string{">= 25.1.rc3.2", "25.1.rc3.2"} {
		t.Run("valid_"+specVal, func(t *testing.T) {
			got, err := (&softwareChecker{spec: &config.AscendSpec{DriverVersion: specVal, FirmwareVersion: ">=9.2.0.105.200"}}).Check(context.Background(), &collector.Snapshot{DriverVersion: "25.1.rc3.2", Firmware: &fw})
			require.NoError(t, err)
			require.Equal(t, consts.StatusNormal, got.Status)
			require.Equal(t, consts.LevelInfo, got.Level)
			require.Empty(t, got.Detail)
		})
	}
	t.Run("valid bare spec still catches a lower driver", func(t *testing.T) {
		got, err := (&softwareChecker{spec: &config.AscendSpec{DriverVersion: "25.1.rc4.1", FirmwareVersion: ">=9.2.0.105.200"}}).Check(context.Background(), &collector.Snapshot{DriverVersion: "25.1.rc3.2", Firmware: &fw})
		require.NoError(t, err)
		require.Equal(t, consts.StatusAbnormal, got.Status)
		require.Equal(t, consts.LevelWarning, got.Level)
	})
}

func TestSoftwareCheckerWarnsOncePerDistinctMalformedSpec(t *testing.T) {
	fw := "9.2.0.105.200"
	c := &softwareChecker{spec: &config.AscendSpec{DriverVersion: ">=25..1", FirmwareVersion: ">=9.2.0.105.200"}}
	snap := &collector.Snapshot{DriverVersion: "25.1.rc3.2", Firmware: &fw}

	var buf bytes.Buffer
	oldOut := logrus.StandardLogger().Out
	logrus.SetOutput(&buf)
	defer logrus.SetOutput(oldOut)

	for i := 0; i < 3; i++ {
		got, err := c.Check(context.Background(), snap)
		require.NoError(t, err)
		require.Equal(t, consts.StatusNormal, got.Status)
		require.Contains(t, got.Detail, "not comparable", "Detail must stay on every result")
	}
	require.Equal(t, 1, strings.Count(buf.String(), "is not comparable"), "warn at most once per distinct spec value")

	// A different malformed value warns again.
	c.spec = &config.AscendSpec{DriverVersion: ">=25..2", FirmwareVersion: ">=9.2.0.105.200"}
	_, err := c.Check(context.Background(), snap)
	require.NoError(t, err)
	require.Equal(t, 2, strings.Count(buf.String(), "is not comparable"))
}

func TestSoftwareCheckerLowDriverAgainstSpec(t *testing.T) {
	fw := "9.2.0.105.200"
	spec := &config.AscendSpec{DriverVersion: ">=25.1.rc4.1", FirmwareVersion: ">=9.2.0.105.200"}
	got, err := (&softwareChecker{spec: spec}).Check(context.Background(), &collector.Snapshot{DriverVersion: "25.1.rc3.2", Firmware: &fw})
	require.NoError(t, err)
	require.Equal(t, consts.StatusAbnormal, got.Status)
	require.Equal(t, consts.LevelWarning, got.Level)
	require.Contains(t, got.Detail, "lower than spec")
}

func TestTemperatureScannerReportsHighestLevelAcrossDevices(t *testing.T) {
	warn, crit := 70.0, 90.0
	t0, t5 := 75, 95
	got, err := (&temperatureChecker{spec: &config.AscendSpec{Temperature: config.TemperatureSpec{WarningC: &warn, CriticalC: &crit}}}).Check(context.Background(), &collector.Snapshot{
		Devices: []collector.DeviceSnapshot{{ID: 0, Temperature: &t0}, {ID: 5, Temperature: &t5}},
	})
	require.NoError(t, err)
	require.Equal(t, consts.StatusAbnormal, got.Status)
	require.Equal(t, consts.LevelCritical, got.Level)
	require.Equal(t, "0,5", got.Device)
	require.Contains(t, got.Detail, "device 5")
}

func TestPowerVoltageScansAllDevices(t *testing.T) {
	maxW := 400.0
	p0, p3 := float32(420.0), float32(450.0)
	got, err := (&powerVoltageChecker{spec: &config.AscendSpec{Power: config.PowerSpec{MaxW: &maxW}}}).Check(context.Background(), &collector.Snapshot{
		Devices: []collector.DeviceSnapshot{{ID: 0, Power: &p0}, {ID: 3, Power: &p3}},
	})
	require.NoError(t, err)
	require.Equal(t, consts.StatusAbnormal, got.Status)
	require.Equal(t, consts.LevelWarning, got.Level)
	require.Equal(t, "0,3", got.Device)
}

func TestDeviceLostMatrix(t *testing.T) {
	sysfsOK := func(n int) func(*collector.Snapshot) (int, error) {
		return func(*collector.Snapshot) (int, error) { return n, nil }
	}
	sysfsErr := func(*collector.Snapshot) (int, error) {
		return 0, errors.New("stat /sys/class/devdrv-class: no such file or directory")
	}
	for _, tc := range []struct {
		name       string
		dcmi       int
		sysfs      func(*collector.Snapshot) (int, error)
		wantStatus string
		wantLevel  string
		wantErr    string
	}{
		{"DCMI 7/8 sysfs 7 is a dropped card", 7, sysfsOK(7), consts.StatusAbnormal, consts.LevelCritical, "NPUDeviceLost"},
		{"DCMI 7/8 sysfs 8 is a collection failure", 7, sysfsOK(8), consts.StatusAbnormal, consts.LevelCritical, "NPUCollectionFailed"},
		{"DCMI 7/8 sysfs unreadable is Critical collection failure", 7, sysfsErr, consts.StatusAbnormal, consts.LevelCritical, "NPUCollectionFailed"},
		{"DCMI 7/8 sysfs nil counter is Critical", 7, nil, consts.StatusAbnormal, consts.LevelCritical, "NPUCollectionFailed"},
		{"DCMI 8/8 sysfs 8 is normal", 8, sysfsOK(8), consts.StatusNormal, consts.LevelInfo, "NPUDeviceLost"},
		{"DCMI 8/8 sysfs unreadable is normal", 8, sysfsErr, consts.StatusNormal, consts.LevelInfo, "NPUDeviceLost"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checker := NewDeviceLostChecker(&config.AscendSpec{DeviceCount: 8}, tc.sysfs)
			got, err := checker.Check(context.Background(), &collector.Snapshot{DeviceCount: tc.dcmi, ExpectedCount: 8})
			require.NoError(t, err)
			require.Equal(t, tc.wantStatus, got.Status)
			require.Equal(t, tc.wantLevel, got.Level)
			require.Equal(t, tc.wantErr, got.ErrorName)
		})
	}
}

func checkerNames(checkers []common.Checker) []string {
	names := make([]string, 0, len(checkers))
	for _, c := range checkers {
		names = append(names, c.Name())
	}
	return names
}

func TestNewCheckersHonoursIgnoredList(t *testing.T) {
	spec := &config.AscendSpec{DeviceCount: 8}
	all := []string{"device_lost", "fault_code", "temperature", "power_voltage", "hbm_ecc", "software", "boot", "collect"}

	t.Run("empty list keeps every checker", func(t *testing.T) {
		require.Equal(t, all, checkerNames(NewCheckers(spec, nil)))
		require.Equal(t, all, checkerNames(NewCheckers(spec, []string{})))
	})
	t.Run("named checker is dropped and the others stay", func(t *testing.T) {
		got := checkerNames(NewCheckers(spec, []string{"hbm_ecc"}))
		require.NotContains(t, got, "hbm_ecc")
		require.ElementsMatch(t, []string{"device_lost", "fault_code", "temperature", "power_voltage", "software", "boot", "collect"}, got)
	})
	t.Run("unknown name drops nothing", func(t *testing.T) {
		require.Equal(t, all, checkerNames(NewCheckers(spec, []string{"no_such_checker"})))
	})
	t.Run("collect can be ignored without changing the rest", func(t *testing.T) {
		got := checkerNames(NewCheckers(spec, []string{"collect"}))
		require.NotContains(t, got, "collect")
		require.Equal(t, []string{"device_lost", "fault_code", "temperature", "power_voltage", "hbm_ecc", "software", "boot"}, got)
	})
}

func TestCollectCheckerSurfacesPartialFailuresAsInfo(t *testing.T) {
	got, err := (&collectChecker{}).Check(context.Background(), &collector.Snapshot{
		Devices: []collector.DeviceSnapshot{{ID: 0, HealthOK: true}, {ID: 1}},
		Collection: map[string]collector.CollectionState{
			"inventory": {Success: true}, "fault": {Success: true}, "ecc": {Success: true}, "telemetry": {Success: true},
			"health": {Success: true, Partial: true, PartialErrors: 1},
		},
	})
	require.NoError(t, err)
	require.Equal(t, consts.StatusNormal, got.Status, "a partial failure is not Critical")
	require.Equal(t, consts.LevelInfo, got.Level)
	require.Contains(t, got.Detail, "partial read failures: health 1")
	require.NotEmpty(t, got.ErrorName)
}

func TestBootChecker(t *testing.T) {
	for _, tc := range []struct {
		name       string
		boot       uint32
		wantStatus string
		wantLevel  string
	}{
		{"boot 3 DCMI_BOOT_STATUS_FINISH is normal", 3, consts.StatusNormal, consts.LevelInfo},
		{"boot 16 DCMI_SYSTEM_START_FINISH is normal", 16, consts.StatusNormal, consts.LevelInfo},
		{"boot 0 UNINIT is Critical", 0, consts.StatusAbnormal, consts.LevelCritical},
		{"boot 1 BIOS is Critical", 1, consts.StatusAbnormal, consts.LevelCritical},
		{"boot 2 OS is Critical", 2, consts.StatusAbnormal, consts.LevelCritical},
		{"boot 17 unknown is Critical", 17, consts.StatusAbnormal, consts.LevelCritical},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := tc.boot
			got, err := (&bootChecker{}).Check(context.Background(), &collector.Snapshot{Devices: []collector.DeviceSnapshot{{ID: 1, BootStatus: &v}}})
			require.NoError(t, err)
			require.Equal(t, tc.wantStatus, got.Status)
			require.Equal(t, tc.wantLevel, got.Level)
			require.Equal(t, "NPUBootIncomplete", got.ErrorName)
			if tc.wantStatus == consts.StatusAbnormal {
				require.Equal(t, "1", got.Device)
				require.Equal(t, fmt.Sprint(tc.boot), got.Curr)
			}
		})
	}
	t.Run("boot status read failure is not reported by boot", func(t *testing.T) {
		m := &dcmi.Mock{IDs: []int{0}, BootByID: map[int]uint32{0: 3}, Errors: map[string]error{"boot_status:0": errors.New("boot unavailable")}}
		snap, err := collector.New(m, nil, &config.AscendSpec{DeviceCount: 1}).Collect(context.Background())
		require.NoError(t, err)
		require.Nil(t, snap.Devices[0].BootStatus)
		require.Contains(t, snap.Devices[0].Errors, collector.FieldError{Field: "boot_status", Error: "boot unavailable"})
		got, err := (&bootChecker{}).Check(context.Background(), snap)
		require.NoError(t, err)
		require.Equal(t, consts.StatusNormal, got.Status, "a failed boot read leaves BootStatus nil and is reported by telemetry/collect, not as a wrong boot status")
	})
	t.Run("mock default boot status remains 16", func(t *testing.T) {
		m := &dcmi.Mock{IDs: []int{0}}
		v, err := m.BootStatus(0)
		require.NoError(t, err)
		require.Equal(t, uint32(16), v)
	})
}

func TestFaultCodeCheckerHealthNonZeroWithEmptyListHasDetail(t *testing.T) {
	c := NewFaultCodeChecker(nil)
	for _, tc := range []struct {
		health uint32
		level  string
	}{
		{1, consts.LevelWarning},
		{2, consts.LevelCritical},
		{3, consts.LevelCritical},
		{7, consts.LevelCritical},
	} {
		got, err := c.Check(context.Background(), &collector.Snapshot{
			Devices: []collector.DeviceSnapshot{{ID: 2, Health: tc.health, HealthOK: true}},
		})
		require.NoError(t, err, tc.health)
		require.Equal(t, consts.StatusAbnormal, got.Status, tc.health)
		require.Equal(t, tc.level, got.Level, tc.health)
		require.Equal(t, "2", got.Device, tc.health)
		require.Contains(t, got.Detail, fmt.Sprintf("health=%d", tc.health), tc.health)
		require.Contains(t, got.Detail, "fault code list is empty", tc.health)
	}
	// Health 0 with an empty list is normal and has no detail.
	got, err := c.Check(context.Background(), &collector.Snapshot{
		Devices: []collector.DeviceSnapshot{{ID: 2, Health: 0, HealthOK: true}},
	})
	require.NoError(t, err)
	require.Equal(t, consts.StatusNormal, got.Status)
}

func TestTemperatureCheckerFillsCurrWhenUnconfigured(t *testing.T) {
	t0, t7 := 60, 75
	// No thresholds configured: observe only, Status normal, Curr carries the max.
	got, err := (&temperatureChecker{spec: &config.AscendSpec{}}).Check(context.Background(), &collector.Snapshot{
		Devices: []collector.DeviceSnapshot{{ID: 0, Temperature: &t0}, {ID: 7, Temperature: &t7}},
	})
	require.NoError(t, err)
	require.Equal(t, consts.StatusNormal, got.Status)
	require.Equal(t, consts.LevelInfo, got.Level)
	require.Equal(t, "75", got.Curr)
	// Nil spec is also safe.
	got, err = (&temperatureChecker{}).Check(context.Background(), &collector.Snapshot{Devices: []collector.DeviceSnapshot{{ID: 0, Temperature: &t0}}})
	require.NoError(t, err)
	require.Equal(t, "60", got.Curr)
}

func TestPowerVoltageCheckerFillsCurrWhenUnconfigured(t *testing.T) {
	p0, p3 := float32(100.5), float32(250.25)
	v0, v3 := float32(0.75), float32(0.80)
	got, err := (&powerVoltageChecker{spec: &config.AscendSpec{}}).Check(context.Background(), &collector.Snapshot{
		Devices: []collector.DeviceSnapshot{{ID: 0, Power: &p0, Voltage: &v0}, {ID: 3, Power: &p3, Voltage: &v3}},
	})
	require.NoError(t, err)
	require.Equal(t, consts.StatusNormal, got.Status)
	require.Contains(t, got.Curr, "max power 250.2W")
	require.Contains(t, got.Curr, "voltage 0.75-0.80V")
	got, err = (&powerVoltageChecker{}).Check(context.Background(), &collector.Snapshot{Devices: []collector.DeviceSnapshot{{ID: 0, Power: &p0}}})
	require.NoError(t, err)
	require.Contains(t, got.Curr, "max power 100.5W")
	require.NotContains(t, got.Curr, "voltage")
}
