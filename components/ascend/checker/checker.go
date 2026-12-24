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
	"github.com/scitix/sichek/pkg/ascend/sysfs"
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
	fewer := expected > 0 && s.DeviceCount < expected
	sysfsObserved := 0
	sysfsFewer := false
	if c.sysfsCount != nil {
		sysfsObserved = c.sysfsCount(s)
		sysfsFewer = sysfsObserved < expected
	}
	lost := s.DeviceLostEvidence || (fewer && sysfsFewer)
	r := normal(c.Name(), "NPUDeviceLost")
	if lost {
		r.Status = consts.StatusAbnormal
		r.Level = consts.LevelFatal
		r.Spec = strconv.Itoa(expected)
		r.Curr = strconv.Itoa(s.DeviceCount)
		r.Detail = fmt.Sprintf("expected %d devices, found %d", expected, s.DeviceCount)
		r.Device = "node"
		return r, nil
	}
	// DCMI reports fewer devices than expected, but sysfs disagrees (or could
	// not be read): the cards are present so this is a collection failure, not
	// a dropped card. Never let the disagreement pass as healthy.
	if fewer {
		r.ErrorName = "NPUCollectionFailed"
		r.Status = consts.StatusAbnormal
		r.Level = consts.LevelCritical
		r.Spec = strconv.Itoa(expected)
		r.Curr = strconv.Itoa(s.DeviceCount)
		if c.sysfsCount == nil {
			r.Detail = fmt.Sprintf("DCMI reports %d of %d devices but sysfs could not be verified", s.DeviceCount, expected)
		} else {
			r.Detail = fmt.Sprintf("DCMI reports %d of %d devices while sysfs shows %d; DCMI enumeration is unreliable", s.DeviceCount, expected, sysfsObserved)
		}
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
		if d.HealthOK {
			switch {
			case d.Health == 1:
				level = consts.LevelWarning
			case d.Health >= 2:
				level = consts.LevelCritical
			}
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
	sysfsCount := func(*collector.Snapshot) int { return sysfs.NewReader("").DavinciCount() }
	return []common.Checker{
		NewDeviceLostChecker(spec, sysfsCount),
		NewFaultCodeChecker(spec.FaultCodeOverrides),
		&temperatureChecker{spec: spec},
		&powerVoltageChecker{spec: spec},
		&hbmECCChecker{spec: spec},
		&softwareChecker{spec: spec},
		&bootChecker{},
		&collectChecker{},
	}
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
	level := consts.LevelInfo
	var devices, details []string
	for _, d := range s.Devices {
		if d.Temperature == nil {
			continue
		}
		v := float64(*d.Temperature)
		devLevel := consts.LevelInfo
		if c.spec.Temperature.CriticalC != nil && v >= *c.spec.Temperature.CriticalC {
			devLevel = consts.LevelCritical
		} else if c.spec.Temperature.WarningC != nil && v >= *c.spec.Temperature.WarningC {
			devLevel = consts.LevelWarning
		}
		if devLevel == consts.LevelInfo {
			continue
		}
		devices = append(devices, strconv.Itoa(d.ID))
		details = append(details, fmt.Sprintf("device %d %d°C (%s)", d.ID, *d.Temperature, devLevel))
		if consts.LevelPriority[devLevel] > consts.LevelPriority[level] {
			level = devLevel
		}
	}
	if level != consts.LevelInfo {
		r.Status = consts.StatusAbnormal
		r.Level = level
		r.Device = strings.Join(devices, ",")
		r.Detail = strings.Join(details, "; ")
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
	level := consts.LevelInfo
	var devices, details []string
	for _, d := range s.Devices {
		devLevel := consts.LevelInfo
		if d.Power != nil && c.spec.Power.MaxW != nil && float64(*d.Power) > *c.spec.Power.MaxW {
			devLevel = consts.LevelWarning
			details = append(details, fmt.Sprintf("device %d power %.1fW > %.1fW", d.ID, *d.Power, *c.spec.Power.MaxW))
		}
		if d.Voltage != nil && c.spec.Voltage.MinV != nil && float64(*d.Voltage) < *c.spec.Voltage.MinV {
			devLevel = consts.LevelWarning
			details = append(details, fmt.Sprintf("device %d voltage %.2fV < %.2fV", d.ID, *d.Voltage, *c.spec.Voltage.MinV))
		}
		if d.Voltage != nil && c.spec.Voltage.MaxV != nil && float64(*d.Voltage) > *c.spec.Voltage.MaxV {
			devLevel = consts.LevelWarning
			details = append(details, fmt.Sprintf("device %d voltage %.2fV > %.2fV", d.ID, *d.Voltage, *c.spec.Voltage.MaxV))
		}
		if devLevel == consts.LevelInfo {
			continue
		}
		devices = append(devices, strconv.Itoa(d.ID))
		if consts.LevelPriority[devLevel] > consts.LevelPriority[level] {
			level = devLevel
		}
	}
	if level != consts.LevelInfo {
		r.Status = consts.StatusAbnormal
		r.Level = level
		r.Device = strings.Join(devices, ",")
		r.Detail = strings.Join(details, "; ")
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
		if s.StaleRounds > 3 {
			r.Status = consts.StatusAbnormal
			r.Level = consts.LevelCritical
			r.Detail = fmt.Sprintf("collector returned a stale snapshot for %d rounds", s.StaleRounds)
			return r, nil
		}
		r.Detail = fmt.Sprintf("stale for %d rounds", s.StaleRounds)
		return r, nil
	}
	for _, source := range []string{"inventory", "health", "fault", "ecc", "telemetry"} {
		state, ok := s.Collection[source]
		if ok && !state.Success {
			r.Status = consts.StatusAbnormal
			r.Level = consts.LevelCritical
			r.Detail = source + ": " + state.Error
			return r, nil
		}
	}
	for source, state := range s.Collection {
		if !state.Success {
			r.Status = consts.StatusAbnormal
			r.Level = consts.LevelCritical
			r.Detail = source + ": " + state.Error
			return r, nil
		}
	}
	if len(s.Devices) > 0 {
		allFailed := true
		for _, d := range s.Devices {
			if d.HealthOK {
				allFailed = false
				break
			}
		}
		if allFailed {
			r.Status = consts.StatusAbnormal
			r.Level = consts.LevelCritical
			r.Detail = fmt.Sprintf("health read failed on all %d devices", len(s.Devices))
			return r, nil
		}
	}
	return r, nil
}

type hbmECCChecker struct{ spec *config.AscendSpec }

func (c *hbmECCChecker) Name() string { return "hbm_ecc" }

func (c *hbmECCChecker) Check(_ context.Context, data any) (*common.CheckerResult, error) {
	s, ok := data.(*collector.Snapshot)
	if !ok {
		return nil, fmt.Errorf("expected ascend snapshot")
	}
	r := normal("hbm_ecc", "NPUHBMECCError")
	level := consts.LevelInfo
	var devices, details []string
	for _, delta := range s.ECCDelta {
		if delta.Baseline {
			continue
		}
		devLevel := consts.LevelInfo
		if delta.TotalDoubleBitDelta > 0 || delta.DoubleBitIsolatedPagesDelta > 0 {
			devLevel = consts.LevelCritical
			details = append(details, fmt.Sprintf("device %d double-bit ECC delta %d, isolated pages delta %d", delta.Device, delta.TotalDoubleBitDelta, delta.DoubleBitIsolatedPagesDelta))
		} else if c.spec != nil && c.spec.HBMECC.SingleBitDeltaPerInterval > 0 && uint64(delta.TotalSingleBitDelta) > c.spec.HBMECC.SingleBitDeltaPerInterval {
			devLevel = consts.LevelWarning
			details = append(details, fmt.Sprintf("device %d single-bit ECC delta %d > %d", delta.Device, delta.TotalSingleBitDelta, c.spec.HBMECC.SingleBitDeltaPerInterval))
		}
		if devLevel == consts.LevelInfo {
			continue
		}
		devices = append(devices, strconv.Itoa(delta.Device))
		if consts.LevelPriority[devLevel] > consts.LevelPriority[level] {
			level = devLevel
		}
	}
	if level != consts.LevelInfo {
		r.Status = consts.StatusAbnormal
		r.Level = level
		r.Device = strings.Join(devices, ",")
		r.Detail = strings.Join(details, "; ")
	}
	return r, nil
}

type softwareChecker struct{ spec *config.AscendSpec }

func (c *softwareChecker) Name() string { return "software" }

func (c *softwareChecker) Check(_ context.Context, data any) (*common.CheckerResult, error) {
	s, ok := data.(*collector.Snapshot)
	if !ok {
		return nil, fmt.Errorf("expected ascend snapshot")
	}
	r := normal("software", "NPUSoftwareVersionLow")
	wantDriver := ""
	wantFirmware := ""
	if c.spec != nil {
		wantDriver = c.spec.DriverVersion
		wantFirmware = c.spec.FirmwareVersion
	}
	var details, versionErrs []string
	for _, ve := range s.VersionErrors {
		versionErrs = append(versionErrs, fmt.Sprintf("%s: %s", ve.Field, ve.Error))
	}
	level := consts.LevelInfo
	curr := []string{}
	if s.DriverVersion != "" {
		curr = append(curr, s.DriverVersion)
	}
	if s.Firmware != nil && *s.Firmware != "" {
		curr = append(curr, *s.Firmware)
	}
	r.Curr = strings.Join(curr, ",")
	r.Spec = strings.Join([]string{wantDriver, wantFirmware}, ",")
	driverDown := false
	if s.DriverVersion == "" {
		driverDown = true
		details = append(details, "driver version unreadable")
	} else if wantDriver != "" {
		cmp, err := compareAscendVersion(s.DriverVersion, strings.TrimPrefix(wantDriver, ">="))
		if err != nil {
			level = consts.LevelWarning
			details = append(details, fmt.Sprintf("driver version %q not comparable with spec %q: %v", s.DriverVersion, wantDriver, err))
		} else if cmp < 0 {
			level = consts.LevelWarning
			details = append(details, fmt.Sprintf("driver version %s is lower than spec %s", s.DriverVersion, wantDriver))
		}
	}
	firmwareDown := false
	if s.Firmware == nil || *s.Firmware == "" {
		firmwareDown = true
		details = append(details, "firmware version unreadable")
	} else if wantFirmware != "" {
		cmp, err := compareAscendVersion(*s.Firmware, strings.TrimPrefix(wantFirmware, ">="))
		if err != nil {
			level = consts.LevelWarning
			details = append(details, fmt.Sprintf("firmware version %q not comparable with spec %q: %v", *s.Firmware, wantFirmware, err))
		} else if cmp < 0 {
			level = consts.LevelWarning
			details = append(details, fmt.Sprintf("firmware version %s is lower than spec %s", *s.Firmware, wantFirmware))
		}
	}
	if driverDown || firmwareDown {
		level = consts.LevelWarning
		if len(versionErrs) > 0 {
			details = append(details, strings.Join(versionErrs, "; "))
		}
		details = append(details, fmt.Sprintf("raw driver=%q firmware=%q", s.DriverVersion, derefString(s.Firmware)))
	}
	if level != consts.LevelInfo {
		r.Status = consts.StatusAbnormal
		r.Level = level
		r.Detail = strings.Join(details, "; ")
		r.Suggestion = "check DCMI firmware/driver versions and update to the spec baseline"
	}
	return r, nil
}

// compareAscendVersion compares two Ascend software version strings and returns
// -1 if have < want, 0 if equal, 1 if have > want. Each dot-separated segment
// is a numeric prefix plus an optional pre-release tag, ordered
// dev < alpha < beta < rc < release (a plain numeric segment is a release).
func compareAscendVersion(have, want string) (int, error) {
	hv, err := parseAscendVersion(have)
	if err != nil {
		return 0, err
	}
	wv, err := parseAscendVersion(want)
	if err != nil {
		return 0, err
	}
	n := len(hv)
	if len(wv) > n {
		n = len(wv)
	}
	for i := 0; i < n; i++ {
		a, b := ascendSegment{}, ascendSegment{}
		if i < len(hv) {
			a = hv[i]
		}
		if i < len(wv) {
			b = wv[i]
		}
		if a.num != b.num {
			if a.num < b.num {
				return -1, nil
			}
			return 1, nil
		}
		if a.rank != b.rank {
			if a.rank < b.rank {
				return -1, nil
			}
			return 1, nil
		}
	}
	return 0, nil
}

type ascendSegment struct {
	num  int
	rank int
}

func parseAscendVersion(v string) ([]ascendSegment, error) {
	v = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(v), "v"))
	if v == "" {
		return nil, fmt.Errorf("empty version")
	}
	parts := strings.Split(v, ".")
	out := make([]ascendSegment, 0, len(parts))
	for _, p := range parts {
		lower := strings.ToLower(p)
		digits, tag := lower, ""
		// Numeric prefix form ("3rc") and pre-release prefix form ("rc3") are
		// both accepted; the real driver reports 25.1.rc3.2.
		i := 0
		for i < len(lower) && lower[i] >= '0' && lower[i] <= '9' {
			i++
		}
		if i > 0 {
			digits, tag = lower[:i], lower[i:]
		} else {
			j := 0
			for j < len(lower) && lower[j] >= 'a' && lower[j] <= 'z' {
				j++
			}
			if j == 0 || j == len(lower) {
				return nil, fmt.Errorf("invalid version segment %q", p)
			}
			tag, digits = lower[:j], lower[j:]
		}
		num, err := strconv.Atoi(digits)
		if err != nil {
			return nil, fmt.Errorf("invalid version segment %q: %w", p, err)
		}
		rank, ok := ascendTagRank(tag)
		if !ok {
			return nil, fmt.Errorf("unknown version tag %q", tag)
		}
		out = append(out, ascendSegment{num: num, rank: rank})
	}
	return out, nil
}

func ascendTagRank(tag string) (int, bool) {
	switch tag {
	case "":
		return 5, true
	case "dev":
		return 0, true
	case "alpha":
		return 1, true
	case "beta":
		return 2, true
	case "rc":
		return 3, true
	default:
		return 0, false
	}
}

func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
