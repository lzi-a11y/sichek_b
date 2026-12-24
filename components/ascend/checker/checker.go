package checker

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/scitix/sichek/components/ascend/collector"
	"github.com/scitix/sichek/components/ascend/config"
	"github.com/scitix/sichek/components/common"
	"github.com/scitix/sichek/consts"
	"github.com/scitix/sichek/pkg/ascend/faultcode"
)

type deviceLostChecker struct {
	spec       *config.AscendSpec
	sysfsCount func(*collector.Snapshot) int
}

func NewDeviceLostChecker(spec *config.AscendSpec, sysfsCount func(*collector.Snapshot) int) common.Checker {
	return &deviceLostChecker{spec: spec, sysfsCount: sysfsCount}
}
func (c *deviceLostChecker) Name() string { return "device_lost" }
func (c *deviceLostChecker) Check(_ context.Context, data any) (*common.CheckerResult, error) {
	s, ok := data.(*collector.Snapshot)
	if !ok {
		return nil, fmt.Errorf("expected ascend snapshot")
	}
	expected := c.spec.DeviceCount
	if expected == 0 {
		expected = s.ExpectedCount
	}
	lost := s.DeviceLostEvidence || (expected > 0 && s.DeviceCount < expected && c.sysfsCount == nil)
	r := normal(c.Name(), "NPUDeviceLost")
	if lost {
		r.Status = consts.StatusAbnormal
		r.Level = consts.LevelCritical
		r.Spec = strconv.Itoa(expected)
		r.Curr = strconv.Itoa(s.DeviceCount)
		r.Detail = fmt.Sprintf("expected %d devices, found %d", expected, s.DeviceCount)
		r.Device = "node"
	}
	return r, nil
}

type faultCodeChecker struct{ overrides map[string]string }

func NewFaultCodeChecker(overrides map[string]string) common.Checker {
	return &faultCodeChecker{overrides: overrides}
}
func (c *faultCodeChecker) Name() string { return "fault_code" }
func (c *faultCodeChecker) Check(_ context.Context, data any) (*common.CheckerResult, error) {
	s, ok := data.(*collector.Snapshot)
	if !ok {
		return nil, fmt.Errorf("expected ascend snapshot")
	}
	r := normal(c.Name(), "NPUFaultCode")
	highest := consts.LevelInfo
	var devices []string
	var details []string
	for _, d := range s.Devices {
		level := consts.LevelInfo
		if d.Health == 1 {
			level = consts.LevelWarning
		}
		if d.Health >= 2 {
			level = consts.LevelCritical
		}
		if d.Health == 0xFFFFFFFF {
			level = consts.LevelCritical
		}
		for _, fc := range d.FaultCodes {
			info, _ := faultcode.Lookup(fc.Code, c.overrides)
			if consts.LevelPriority[info.Level] > consts.LevelPriority[level] {
				level = info.Level
			}
			details = append(details, fmt.Sprintf("device %d code 0x%X %s", d.ID, fc.Code, fc.Description))
		}
		if level != consts.LevelInfo {
			devices = append(devices, strconv.Itoa(d.ID))
		}
		if consts.LevelPriority[level] > consts.LevelPriority[highest] {
			highest = level
		}
	}
	if highest != consts.LevelInfo {
		r.Status = consts.StatusAbnormal
		r.Level = highest
		r.Device = strings.Join(devices, ",")
		r.Detail = strings.Join(details, "; ")
	}
	return r, nil
}
func normal(name, errorName string) *common.CheckerResult {
	return &common.CheckerResult{Name: name, ErrorName: errorName, Status: consts.StatusNormal, Level: consts.LevelInfo}
}

func NewCheckers(spec *config.AscendSpec) []common.Checker {
	return []common.Checker{NewDeviceLostChecker(spec, nil), NewFaultCodeChecker(spec.FaultCodeOverrides), &temperatureChecker{spec: spec}, &powerVoltageChecker{spec: spec}, &bootChecker{}, &collectChecker{}}
}

type temperatureChecker struct{ spec *config.AscendSpec }

func (c *temperatureChecker) Name() string { return "temperature" }
func (c *temperatureChecker) Check(_ context.Context, data any) (*common.CheckerResult, error) {
	s, ok := data.(*collector.Snapshot)
	if !ok {
		return nil, fmt.Errorf("expected ascend snapshot")
	}
	r := normal(c.Name(), "NPUTemperatureHigh")
	if c.spec.Temperature.WarningC == nil && c.spec.Temperature.CriticalC == nil {
		return r, nil
	}
	for _, d := range s.Devices {
		if d.Temperature == nil {
			continue
		}
		v := float64(*d.Temperature)
		if c.spec.Temperature.CriticalC != nil && v >= *c.spec.Temperature.CriticalC {
			r.Status = consts.StatusAbnormal
			r.Level = consts.LevelCritical
			r.Device = strconv.Itoa(d.ID)
			r.Curr = strconv.Itoa(*d.Temperature)
			return r, nil
		}
		if c.spec.Temperature.WarningC != nil && v >= *c.spec.Temperature.WarningC {
			r.Status = consts.StatusAbnormal
			r.Level = consts.LevelWarning
			r.Device = strconv.Itoa(d.ID)
			r.Curr = strconv.Itoa(*d.Temperature)
			return r, nil
		}
	}
	return r, nil
}

type powerVoltageChecker struct{ spec *config.AscendSpec }

func (c *powerVoltageChecker) Name() string { return "power_voltage" }
func (c *powerVoltageChecker) Check(_ context.Context, data any) (*common.CheckerResult, error) {
	s, ok := data.(*collector.Snapshot)
	if !ok {
		return nil, fmt.Errorf("expected ascend snapshot")
	}
	r := normal(c.Name(), "NPUPowerVoltageAbnormal")
	for _, d := range s.Devices {
		if d.Power != nil && c.spec.Power.MaxW != nil && float64(*d.Power) > *c.spec.Power.MaxW {
			r.Status = consts.StatusAbnormal
			r.Level = consts.LevelWarning
			r.Device = strconv.Itoa(d.ID)
			r.Curr = fmt.Sprintf("%.1fW", *d.Power)
			return r, nil
		}
		if d.Voltage != nil && c.spec.Voltage.MinV != nil && float64(*d.Voltage) < *c.spec.Voltage.MinV {
			r.Status = consts.StatusAbnormal
			r.Level = consts.LevelWarning
			r.Device = strconv.Itoa(d.ID)
			return r, nil
		}
		if d.Voltage != nil && c.spec.Voltage.MaxV != nil && float64(*d.Voltage) > *c.spec.Voltage.MaxV {
			r.Status = consts.StatusAbnormal
			r.Level = consts.LevelWarning
			r.Device = strconv.Itoa(d.ID)
			return r, nil
		}
	}
	return r, nil
}

type bootChecker struct{}

func (*bootChecker) Name() string { return "boot" }
func (*bootChecker) Check(_ context.Context, data any) (*common.CheckerResult, error) {
	s, ok := data.(*collector.Snapshot)
	if !ok {
		return nil, fmt.Errorf("expected ascend snapshot")
	}
	r := normal("boot", "NPUBootIncomplete")
	for _, d := range s.Devices {
		if d.BootStatus != nil && *d.BootStatus != 3 && *d.BootStatus != 16 {
			r.Status = consts.StatusAbnormal
			r.Level = consts.LevelCritical
			r.Device = strconv.Itoa(d.ID)
			r.Curr = strconv.Itoa(int(*d.BootStatus))
			return r, nil
		}
	}
	return r, nil
}

type collectChecker struct{}

func (*collectChecker) Name() string { return "collect" }
func (*collectChecker) Check(_ context.Context, data any) (*common.CheckerResult, error) {
	s, ok := data.(*collector.Snapshot)
	if !ok {
		return nil, fmt.Errorf("expected ascend snapshot")
	}
	r := normal("collect", "NPUCollectionFailed")
	if s.Stale {
		r.Status = consts.StatusAbnormal
		r.Level = consts.LevelCritical
		r.Detail = "collector returned stale snapshot"
		return r, nil
	}
	for source, state := range s.Collection {
		if !state.Success {
			r.Status = consts.StatusAbnormal
			r.Level = consts.LevelCritical
			r.Detail = source + ": " + state.Error
			return r, nil
		}
	}
	return r, nil
}
