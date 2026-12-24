/*
Copyright 2024 The Scitix Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
*/
package dcmi

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

var ErrUnsupported = errors.New("dcmi operation unsupported")

type Error struct {
	Op   string
	Code int
}

func (e *Error) Error() string        { return fmt.Sprintf("%s failed with DCMI code %d", e.Op, e.Code) }
func (e *Error) Is(target error) bool { return target == ErrUnsupported && e.Code == -8255 }
func wrap(op string, code int) error {
	if code == 0 {
		return nil
	}
	return &Error{Op: op, Code: code}
}

type Interface interface {
	Init() error
	DeviceList() ([]int, error)
	Health(int) (uint32, error)
	ErrorCodes(int) ([]uint64, error)
	ErrorInfo(int, uint64) (string, error)
	Temperature(int) (int, error)
	Power(int) (float32, error)
	Voltage(int) (float32, error)
	HBM(int) (HBMInfo, error)
	ECC(int) (ECCInfo, error)
	MultiUtil(int) (UtilizationInfo, error)
	BootStatus(int) (uint32, error)
	PortList(int) ([]PortInfo, error)
	PortPktStats(int, int, int) (PortPktStats, error)
	DriverHealth() (uint32, error)
	Versions() (Versions, error)
	ComponentVersion(dev int, typ int) (string, error)
	Close()
}

// ComponentTypeIMU is the DCMI component type for the in-band management unit.
const ComponentTypeIMU = 8

type Dynamic struct{ path string }
type HBMInfo struct {
	MemorySize        uint64
	Frequency         uint32
	MemoryUsage       uint64
	Temperature       int
	BandwidthUtilRate uint32
}
type ECCInfo struct {
	Enabled                                                                                              bool
	SingleBit, DoubleBit, TotalSingleBit, TotalDoubleBit, SingleBitIsolatedPages, DoubleBitIsolatedPages uint32
}
type UtilizationInfo struct {
	AIC, AIV, AICore, NPU uint32
}
type PortInfo struct{ Mode, UDie, Port int }
type PortPktStats struct {
	Mode                                              int
	CRCErrorSum, CoreMIBRxPFCPkts, RXDMAICRCErrQueue0 uint64
	// Counters holds every dcmi_port_pkt_stats_info counter field between
	// port_mode and reserved, keyed by the exact header field name.
	Counters map[string]uint64 `json:"counters,omitempty"`
}
type Versions struct{ DCMI, Driver string }

func Open(path string) (*Dynamic, error) {
	if path == "" {
		path = resolveLibraryPath()
	}
	if path == "" {
		return nil, fmt.Errorf("libdcmi.so not found")
	}
	d := &Dynamic{path: path}
	if err := d.open(path); err != nil {
		return nil, err
	}
	return d, nil
}
func resolveLibraryPath() string {
	if p := strings.TrimSpace(os.Getenv("SICHEK_ASCEND_DCMI_PATH")); p != "" {
		return p
	}
	if out, err := exec.Command("ldconfig", "-p").Output(); err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			if strings.Contains(line, "libdcmi.so") && strings.Contains(line, "=>") {
				parts := strings.Split(line, "=>")
				if len(parts) == 2 {
					return strings.TrimSpace(parts[1])
				}
			}
		}
	}
	p := "/usr/local/Ascend/driver/lib64/driver/libdcmi.so"
	if _, err := os.Stat(p); err == nil {
		return filepath.Clean(p)
	}
	return ""
}
func (d *Dynamic) Close() {
	if d != nil {
		d.close()
	}
}
func (d *Dynamic) Init() error { return wrap("init", cInit()) }
func (d *Dynamic) DeviceList() ([]int, error) {
	ids, n, rc := cDeviceList(256)
	if err := wrap("device_list", rc); err != nil {
		return nil, err
	}
	if ids == nil {
		return nil, fmt.Errorf("device_list returned invalid count %d", n)
	}
	return ids, nil
}
func (d *Dynamic) Health(id int) (uint32, error) { v, rc := cHealth(id); return v, wrap("health", rc) }
func (d *Dynamic) ErrorCodes(id int) ([]uint64, error) {
	codes, n, rc := cErrorCodes(id, 128)
	if err := wrap("error_codes", rc); err != nil {
		return nil, err
	}
	if n < 0 || n > 128 {
		return nil, fmt.Errorf("error_codes returned invalid count %d", n)
	}
	return codes, nil
}
func (d *Dynamic) ErrorInfo(id int, code uint64) (string, error) {
	v, rc := cErrorInfo(id, code)
	return strings.TrimRight(v, "\x00"), wrap("error_info", rc)
}
func (d *Dynamic) Temperature(id int) (int, error) {
	v, rc := cTemperature(id)
	return v, wrap("temperature", rc)
}
func (d *Dynamic) Power(id int) (float32, error) {
	v, rc := cPower(id)
	return float32(v) / 10, wrap("power", rc)
}
func (d *Dynamic) Voltage(id int) (float32, error) {
	v, rc := cVoltage(id)
	return float32(v) / 100, wrap("voltage", rc)
}
func (d *Dynamic) HBM(id int) (HBMInfo, error) { v, rc := cHBM(id); return v, wrap("hbm", rc) }
func (d *Dynamic) ECC(id int) (ECCInfo, error) { v, rc := cECC(id); return v, wrap("ecc", rc) }
func (d *Dynamic) MultiUtil(id int) (UtilizationInfo, error) {
	v, rc := cMultiUtil(id)
	return v, wrap("multi_util", rc)
}
func (d *Dynamic) BootStatus(id int) (uint32, error) {
	v, rc := cBoot(id)
	return v, wrap("boot_status", rc)
}
func (d *Dynamic) PortList(id int) ([]PortInfo, error) {
	ports, n, rc := cPortList(id)
	if err := wrap("port_list", rc); err != nil {
		return nil, err
	}
	if n < 0 || n > 128 {
		return nil, fmt.Errorf("invalid port count %d", n)
	}
	return ports, nil
}
func (d *Dynamic) PortPktStats(id, udie, port int) (PortPktStats, error) {
	v, rc := cPortStats(id, udie, port)
	return v, wrap("port_pkt_stats", rc)
}
func (d *Dynamic) DriverHealth() (uint32, error) {
	v, rc := cDriverHealth()
	return v, wrap("driver_health", rc)
}
func (d *Dynamic) ComponentVersion(id, typ int) (string, error) {
	v, rc := cComponentVersion(id, typ)
	return strings.TrimSpace(strings.TrimRight(v, "\x00")), wrap("component_version", rc)
}
func (d *Dynamic) Versions() (Versions, error) {
	v, rc1, rc2 := cVersions()
	if err := wrap("dcmi_version", rc1); err != nil {
		return Versions{}, err
	}
	return v, wrap("driver_version", rc2)
}
