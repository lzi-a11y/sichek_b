package checker

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/scitix/sichek/components/common"
	"github.com/scitix/sichek/components/ubnet/collector"
	"github.com/scitix/sichek/components/ubnet/config"
	"github.com/scitix/sichek/consts"
)

type ubLinkChecker struct{}

func NewUBLinkChecker() common.Checker { return &ubLinkChecker{} }
func (c *ubLinkChecker) Name() string  { return "ub_link" }
func (c *ubLinkChecker) Check(_ context.Context, data any) (*common.CheckerResult, error) {
	s, ok := data.(*collector.Snapshot)
	if !ok {
		return nil, fmt.Errorf("expected ubnet snapshot")
	}
	r := normal(c.Name(), "UBPortDown")
	var down []string
	for _, p := range s.Ports {
		if strings.ToUpper(p.LinkStatus) != "UP" {
			down = append(down, fmt.Sprintf("%d/%d/%d", p.Key.Device, p.Key.UDie, p.Key.Port))
		}
	}
	if len(down) > 0 {
		r.Status = consts.StatusAbnormal
		r.Level = consts.LevelWarning
		if len(down) >= 2 {
			r.Level = consts.LevelCritical
		}
		r.Device = strings.Join(down, ",")
		r.Detail = fmt.Sprintf("%d UB ports are down", len(down))
	}
	return r, nil
}

type ubSpeedChecker struct{ spec *config.UbnetSpec }

func NewUBSpeedChecker(spec *config.UbnetSpec) common.Checker { return &ubSpeedChecker{spec: spec} }
func (c *ubSpeedChecker) Name() string                        { return "ub_speed" }
func (c *ubSpeedChecker) Check(_ context.Context, data any) (*common.CheckerResult, error) {
	s, ok := data.(*collector.Snapshot)
	if !ok {
		return nil, fmt.Errorf("expected ubnet snapshot")
	}
	r := normal(c.Name(), "UBPortSpeedDegraded")
	min := c.spec.MinSpeedGbps
	for _, p := range s.Ports {
		if p.SpeedStatus != "" && p.SpeedStatus != "normal" || p.SpeedGbps > 0 && p.SpeedGbps < min {
			r.Status = consts.StatusAbnormal
			r.Level = consts.LevelCritical
			r.Device = strconv.Itoa(p.Key.Device)
			r.Detail = fmt.Sprintf("port %d/%d speed=%d status=%s", p.Key.UDie, p.Key.Port, p.SpeedGbps, p.SpeedStatus)
			return r, nil
		}
		if p.CapWidth > 0 && p.Width > 0 && p.Width < p.CapWidth {
			r.Status = consts.StatusAbnormal
			r.Level = consts.LevelWarning
			r.Device = strconv.Itoa(p.Key.Device)
			r.Detail = "UB port lane width is below capability"
			return r, nil
		}
	}
	return r, nil
}
func normal(name, errorName string) *common.CheckerResult {
	return &common.CheckerResult{Name: name, ErrorName: errorName, Status: consts.StatusNormal, Level: consts.LevelInfo}
}
func NewCheckers(spec *config.UbnetSpec) []common.Checker {
	return []common.Checker{&ubLostChecker{spec: spec}, NewUBLinkChecker(), NewUBSpeedChecker(spec), &ubErrorsChecker{}, &ubPFCChecker{spec: spec}, &ubNICChecker{}, &ubCollectChecker{}}
}

type ubLostChecker struct{ spec *config.UbnetSpec }

func (c *ubLostChecker) Name() string { return "ub_lost" }
func (c *ubLostChecker) Check(_ context.Context, data any) (*common.CheckerResult, error) {
	s, ok := data.(*collector.Snapshot)
	if !ok {
		return nil, fmt.Errorf("expected ubnet snapshot")
	}
	r := normal(c.Name(), "UBDeviceLost")
	if c.spec.HRN5Count > 0 && len(s.HostPorts) < c.spec.HRN5Count {
		r.Status = consts.StatusAbnormal
		r.Level = consts.LevelCritical
		r.Detail = fmt.Sprintf("expected %d hrn5 ports, found %d", c.spec.HRN5Count, len(s.HostPorts))
		return r, nil
	}
	return r, nil
}

type ubErrorsChecker struct{}

func (*ubErrorsChecker) Name() string { return "ub_errors" }
func (*ubErrorsChecker) Check(_ context.Context, data any) (*common.CheckerResult, error) {
	s, ok := data.(*collector.Snapshot)
	if !ok {
		return nil, fmt.Errorf("expected ubnet snapshot")
	}
	r := normal("ub_errors", "UBPortErrors")
	for _, p := range s.Ports {
		for name, v := range p.CounterDelta {
			if v > 0 && name != "core_mib_rxpfcpkts" {
				r.Status = consts.StatusAbnormal
				r.Level = consts.LevelWarning
				r.Device = fmt.Sprintf("%d/%d/%d", p.Key.Device, p.Key.UDie, p.Key.Port)
				r.Detail = name + " increased"
				return r, nil
			}
		}
	}
	return r, nil
}

type ubPFCChecker struct{ spec *config.UbnetSpec }

func (c *ubPFCChecker) Name() string { return "ub_pfc" }
func (c *ubPFCChecker) Check(_ context.Context, data any) (*common.CheckerResult, error) {
	s, ok := data.(*collector.Snapshot)
	if !ok {
		return nil, fmt.Errorf("expected ubnet snapshot")
	}
	r := normal("ub_pfc", "UBPortPFC")
	if !c.spec.CheckPFC {
		return r, nil
	}
	for _, p := range s.Ports {
		for _, name := range []string{"core_mib_rxpfcpkts", "core_mib_txpfcpkts"} {
			if p.CounterDelta[name] > 0 {
				r.Status = consts.StatusAbnormal
				r.Level = consts.LevelWarning
				r.Device = fmt.Sprintf("%d/%d/%d", p.Key.Device, p.Key.UDie, p.Key.Port)
				r.Detail = name + " increased"
				return r, nil
			}
		}
	}
	return r, nil
}

type ubNICChecker struct{}

func (*ubNICChecker) Name() string { return "ub_nic" }
func (*ubNICChecker) Check(_ context.Context, data any) (*common.CheckerResult, error) {
	s, ok := data.(*collector.Snapshot)
	if !ok {
		return nil, fmt.Errorf("expected ubnet snapshot")
	}
	r := normal("ub_nic", "UBNicAbnormal")
	for _, p := range s.HostPorts {
		if p.State != "4: ACTIVE" || p.PhysState != "5: LinkUp" || p.OperState == "down" || p.OperState == "lowerlayerdown" {
			r.Status = consts.StatusAbnormal
			r.Level = consts.LevelCritical
			r.Device = p.Name
			return r, nil
		}
	}
	return r, nil
}

type ubCollectChecker struct{}

func (*ubCollectChecker) Name() string { return "collect" }
func (*ubCollectChecker) Check(_ context.Context, data any) (*common.CheckerResult, error) {
	s, ok := data.(*collector.Snapshot)
	if !ok {
		return nil, fmt.Errorf("expected ubnet snapshot")
	}
	r := normal("collect", "UBCollectionFailed")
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
