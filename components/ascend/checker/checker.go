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
	"github.com/sirupsen/logrus"
)

type deviceLostChecker struct {
	spec       *config.AscendSpec
	sysfsCount func(*collector.Snapshot) (int, error)
}

func NewDeviceLostChecker(spec *config.AscendSpec, sysfsCount func(*collector.Snapshot) (int, error)) common.Checker {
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
	sysfsErr := fmt.Errorf("sysfs counter not configured")
	sysfsFewer := false
	if c.sysfsCount != nil {
		sysfsObserved, sysfsErr = c.sysfsCount(s)
		sysfsFewer = sysfsErr == nil && sysfsObserved < expected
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
	// DCMI reports fewer devices than expected, but sysfs disagrees or could
	// not be read: the cards are present (or unverified) so this is a
	// collection failure, not a dropped card. Never let it pass as healthy.
	if fewer {
		r.ErrorName = "NPUCollectionFailed"
		r.Status = consts.StatusAbnormal
		r.Level = consts.LevelCritical
		r.Spec = strconv.Itoa(expected)
		r.Curr = strconv.Itoa(s.DeviceCount)
		if sysfsErr != nil {
			r.Detail = fmt.Sprintf("DCMI reports %d of %d devices but sysfs could not be verified: %v", s.DeviceCount, expected, sysfsErr)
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
	sysfsCount := func(*collector.Snapshot) (int, error) { return sysfs.NewReader("").DavinciCount() }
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
	if c.spec == nil || (c.spec.Temperature.WarningC == nil && c.spec.Temperature.CriticalC == nil) {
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
	if c.spec == nil {
		return r, nil
	}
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

// parseVersionSpec extracts the baseline version from a spec string. Only a
// leading ">=" or a bare version are supported; any other operator character
// is a spec configuration error, reported as an error and never as a node
// issue.
func parseVersionSpec(spec string) (string, error) {
	spec = strings.TrimSpace(spec)
	version := strings.TrimPrefix(spec, ">=")
	if version != "" && strings.ContainsAny(version[:1], "<>=!*~") {
		return "", fmt.Errorf("unsupported version operator in spec %q", spec)
	}
	if strings.TrimSpace(version) == "" {
		return "", fmt.Errorf("empty version spec %q", spec)
	}
	return version, nil
}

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
	curr := []string{}
	if s.DriverVersion != "" {
		curr = append(curr, s.DriverVersion)
	}
	if s.Firmware != nil && *s.Firmware != "" {
		curr = append(curr, *s.Firmware)
	}
	specParts := []string{}
	if wantDriver != "" {
		specParts = append(specParts, wantDriver)
	}
	if wantFirmware != "" {
		specParts = append(specParts, wantFirmware)
	}
	r.Curr = strings.Join(curr, ",")
	r.Spec = strings.Join(specParts, ",")
	level := consts.LevelInfo
	judge := func(kind, have, want string) {
		if want == "" {
			// No baseline configured: observe only. An unreadable value with no
			// baseline cannot be judged and must not warn every round.
			if have == "" {
				details = append(details, kind+" version unreadable (no spec baseline configured)")
			}
			return
		}
		wantVersion, err := parseVersionSpec(want)
		if err != nil {
			logrus.WithField("component", "ascend").Warnf("software checker: %s spec value %q is not comparable: %v", kind, want, err)
			details = append(details, fmt.Sprintf("%s spec value %q is not comparable: %v", kind, want, err))
			return
		}
		if have == "" {
			level = consts.LevelWarning
			details = append(details, kind+" version unreadable")
			return
		}
		cmp, err := compareAscendVersion(have, wantVersion)
		if err != nil {
			level = consts.LevelWarning
			details = append(details, fmt.Sprintf("%s version %q not comparable with spec %q: %v", kind, have, want, err))
			return
		}
		if cmp < 0 {
			level = consts.LevelWarning
			details = append(details, fmt.Sprintf("%s version %s is lower than spec %s", kind, have, want))
		}
	}
	judge("driver", s.DriverVersion, wantDriver)
	judge("firmware", derefString(s.Firmware), wantFirmware)
	if level == consts.LevelWarning {
		if len(versionErrs) > 0 {
			details = append(details, strings.Join(versionErrs, "; "))
		}
		details = append(details, fmt.Sprintf("raw driver=%q firmware=%q", s.DriverVersion, derefString(s.Firmware)))
	}
	if level != consts.LevelInfo {
		r.Status = consts.StatusAbnormal
		r.Level = level
		r.Suggestion = "check DCMI firmware/driver versions and update to the spec baseline"
	}
	r.Detail = strings.Join(details, "; ")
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
	// A missing trailing segment is a released zero, not a "dev" zero, so
	// 25.1 == 25.1.0 while 25.1.rc3 < 25.1.rc3.2.
	zero := ascendSegment{num: 0, rank: ascendReleaseRank}
	for i := 0; i < n; i++ {
		a, b := zero, zero
		if i < len(hv) {
			a = hv[i]
		}
		if i < len(wv) {
			b = wv[i]
		}
		// Release ordering dominates the segment number: any release beats any
		// pre-release at the same segment (25.1.rc4.1 < 25.1.0), and within the
		// same tag the numbers order the candidates (rc3 < rc4).
		if a.rank != b.rank {
			if a.rank < b.rank {
				return -1, nil
			}
			return 1, nil
		}
		if a.num != b.num {
			if a.num < b.num {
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

const ascendReleaseRank = 5

func ascendTagRank(tag string) (int, bool) {
	switch tag {
	case "":
		return ascendReleaseRank, true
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
