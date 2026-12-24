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
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/scitix/sichek/components/common"
	"github.com/scitix/sichek/components/ubnet/collector"
	"github.com/scitix/sichek/components/ubnet/config"
	"github.com/scitix/sichek/consts"
)

// errorFields are the UB port counters judged by ub_errors. Counters that are
// not error indicators (drop, loopback, retry, DMA ICRC, PFC) are excluded.
var errorFields = []string{
	"crc_error_sum",
	"route_err_cnt_rx",
	"out_err_cnt_rx",
	"length_err_cnt_rx",
	"err_ind_cnt_rx",
	"out_err_cnt_tx",
	"length_err_cnt_tx",
	"core_mib_rxbadpkts",
	"core_mib_txbadpkts",
	"core_mib_rxbadoctets",
	"core_mib_txbadoctets",
}

var pfcFields = []string{
	"core_mib_rxpfcpkts",
	"core_mib_txpfcpkts",
	"core_mib_rxpausepkts",
	"core_mib_txpausepkts",
}

// nicErrorFields are the NIC counters ub_nic judges. The list is owned by the
// collector, which keeps those counters when it narrows the ethtool stats.
var nicErrorFields = collector.JudgedNICFields

func portName(k collector.PortKey) string {
	return fmt.Sprintf("%d/%d/%d", k.Device, k.UDie, k.Port)
}
func normal(name, errorName string) *common.CheckerResult {
	return &common.CheckerResult{Name: name, ErrorName: errorName, Status: consts.StatusNormal, Level: consts.LevelInfo}
}
func raise(r *common.CheckerResult, level, device, detail string) {
	if consts.LevelPriority[level] > consts.LevelPriority[r.Level] {
		r.Level = level
	}
	if level != consts.LevelInfo {
		r.Status = consts.StatusAbnormal
	}
	if device != "" && !containsEntry(r.Device, device) {
		if r.Device == "" {
			r.Device = device
		} else {
			r.Device = r.Device + "," + device
		}
	}
	if detail != "" {
		if r.Detail == "" {
			r.Detail = detail
		} else {
			r.Detail += "; " + detail
		}
	}
}
func containsEntry(list, item string) bool {
	for _, s := range strings.Split(list, ",") {
		if s == item {
			return true
		}
	}
	return false
}

type ubLinkChecker struct{}

func NewUBLinkChecker() common.Checker { return &ubLinkChecker{} }
func (c *ubLinkChecker) Name() string  { return "ub_link" }
func (c *ubLinkChecker) Check(_ context.Context, data any) (*common.CheckerResult, error) {
	s, ok := data.(*collector.Snapshot)
	if !ok {
		return nil, fmt.Errorf("expected ubnet snapshot")
	}
	r := normal(c.Name(), "UBPortDown")
	devInfoOK := map[int]bool{}
	for _, d := range s.Devices {
		devInfoOK[d.ID] = d.DevInfoOK
	}
	var down []string
	total := 0
	for _, p := range s.Ports {
		if ok, known := devInfoOK[p.Key.Device]; known && !ok {
			continue
		}
		total++
		if p.LinkStatus == "" || strings.EqualFold(p.LinkStatus, "UP") {
			continue
		}
		down = append(down, portName(p.Key))
	}
	if len(down) == 0 {
		return r, nil
	}
	level := consts.LevelWarning
	detail := fmt.Sprintf("%d UB ports are down", len(down))
	if len(down) >= 2 {
		level = consts.LevelCritical
	}
	if total > 0 && len(down) >= total {
		level = consts.LevelCritical
		detail = fmt.Sprintf("%d UB ports are down: all ports down (switch side?)", len(down))
	}
	raise(r, level, strings.Join(down, ","), detail)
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
		name := portName(p.Key)
		if p.SpeedStatus != "" && p.SpeedStatus != "normal" || p.SpeedGbps > 0 && p.SpeedGbps < min {
			raise(r, consts.LevelCritical, name, fmt.Sprintf("port %d/%d speed=%d status=%s", p.Key.UDie, p.Key.Port, p.SpeedGbps, p.SpeedStatus))
		}
		if p.CapWidth > 0 && p.Width > 0 && p.Width < p.CapWidth {
			raise(r, consts.LevelWarning, name, fmt.Sprintf("port %d/%d lane width %d below capability %d", p.Key.UDie, p.Key.Port, p.Width, p.CapWidth))
		}
	}
	return r, nil
}

// NewCheckers builds the checker list, dropping any checker whose Name() is in
// ignored. Unknown names are ignored (same semantics as components/ovs).
func NewCheckers(spec *config.UbnetSpec, ignored []string) []common.Checker {
	all := []common.Checker{&ubLostChecker{spec: spec}, NewUBLinkChecker(), NewUBSpeedChecker(spec), &ubErrorsChecker{spec: spec}, &ubPFCChecker{spec: spec}, &ubNICChecker{}, &ubCollectChecker{}}
	skip := make(map[string]bool, len(ignored))
	for _, name := range ignored {
		skip[name] = true
	}
	active := make([]common.Checker, 0, len(all))
	for _, chk := range all {
		if !skip[chk.Name()] {
			active = append(active, chk)
		}
	}
	return active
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
		raise(r, consts.LevelCritical, "node", fmt.Sprintf("expected %d hrn5 ports, found %d", c.spec.HRN5Count, len(s.HostPorts)))
	}
	for _, d := range s.Devices {
		if !d.PortListOK {
			detail := fmt.Sprintf("device %d port enumeration failed", d.ID)
			for _, e := range d.Errors {
				if strings.HasPrefix(e, "port_list:") {
					detail += ": " + strings.TrimSpace(strings.TrimPrefix(e, "port_list:"))
					break
				}
			}
			raise(r, consts.LevelCritical, strconv.Itoa(d.ID), detail)
			continue
		}
		if c.spec.PortsPerDevice > 0 && d.PortCount != c.spec.PortsPerDevice {
			raise(r, consts.LevelCritical, strconv.Itoa(d.ID), fmt.Sprintf("device %d has %d ports, expected %d", d.ID, d.PortCount, c.spec.PortsPerDevice))
		}
	}
	if c.spec.HRN5Count > 0 && len(s.Ports) == 0 {
		raise(r, consts.LevelCritical, "node", "no UB ports found")
	}
	return r, nil
}

type ubErrorsChecker struct{ spec *config.UbnetSpec }

func (*ubErrorsChecker) Name() string { return "ub_errors" }
func (c *ubErrorsChecker) Check(_ context.Context, data any) (*common.CheckerResult, error) {
	s, ok := data.(*collector.Snapshot)
	if !ok {
		return nil, fmt.Errorf("expected ubnet snapshot")
	}
	r := normal("ub_errors", "UBPortErrors")
	for _, p := range s.Ports {
		for _, name := range errorFields {
			v := p.CounterDelta[name]
			if v == 0 {
				continue
			}
			level := consts.LevelWarning
			if c.spec != nil && c.spec.UBErrorCriticalDelta > 0 && v > c.spec.UBErrorCriticalDelta {
				level = consts.LevelCritical
			}
			raise(r, level, portName(p.Key), fmt.Sprintf("%s increased by %d", name, v))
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
		for _, name := range pfcFields {
			if v := p.CounterDelta[name]; v > 0 {
				raise(r, consts.LevelWarning, portName(p.Key), fmt.Sprintf("%s increased by %d", name, v))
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
			raise(r, consts.LevelCritical, p.Name, fmt.Sprintf("state=%s phys_state=%s oper_state=%s", p.State, p.PhysState, p.OperState))
		}
		for _, name := range nicErrorFields {
			if v := p.CounterDelta[name]; v > 0 {
				raise(r, consts.LevelWarning, p.Name, fmt.Sprintf("%s increased by %d", name, v))
			}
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
	for source, state := range s.Collection {
		if !state.Success {
			raise(r, consts.LevelCritical, "", source+": "+state.Error)
		}
	}
	if s.Stale {
		if s.StaleRounds > 3 {
			raise(r, consts.LevelCritical, "", fmt.Sprintf("stale for %d rounds", s.StaleRounds))
		} else if s.StaleRounds > 0 {
			raise(r, consts.LevelInfo, "", fmt.Sprintf("stale for %d rounds", s.StaleRounds))
		}
	}
	if len(s.HostPorts) == 0 {
		raise(r, consts.LevelCritical, "", "sysfs returned no hrn5 ports")
	}
	return r, nil
}
