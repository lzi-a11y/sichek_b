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
package dcmi

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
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

// Dynamic is one Open of the DCMI library. The C handle is shared and
// reference counted (sichek_dcmi_open / sichek_dcmi_close); Close releases
// this handle's single reference and is idempotent.
type Dynamic struct{ closed atomic.Bool }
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
	d := &Dynamic{}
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

// Close releases this handle's reference to the shared DCMI library. Calling
// it more than once on the same *Dynamic is a no-op: only the first call
// decrements the reference count. After the last handle's Close the library is
// unloaded and further calls return ErrUnsupported.
func (d *Dynamic) Close() {
	if d != nil && d.closed.CompareAndSwap(false, true) {
		d.close()
	}
}
func (d *Dynamic) Init() error { return wrap("init", cInit()) }
func (d *Dynamic) DeviceList() ([]int, error) {
	return cDeviceList(256)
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
	return cPortList(id)
}
func (d *Dynamic) PortPktStats(id, udie, port int) (PortPktStats, error) {
	return cPortStats(id, udie, port)
}
func (d *Dynamic) DriverHealth() (uint32, error) {
	v, rc := cDriverHealth()
	return v, wrap("driver_health", rc)
}
func (d *Dynamic) ComponentVersion(id, typ int) (string, error) {
	v, rc := cComponentVersion(id, typ)
	return trimVersionBuffer(v), wrap("component_version", rc)
}
func trimVersionBuffer(v string) string {
	return strings.TrimSpace(strings.TrimRight(v, "\x00"))
}
func (d *Dynamic) Versions() (Versions, error) {
	v, rc1, rc2 := cVersions()
	if err := wrap("dcmi_version", rc1); err != nil {
		return Versions{}, err
	}
	// The C calls fill a fixed-size buffer that is zero-initialised on the Go
	// side, so the returned strings carry trailing NULs unless trimmed here.
	return Versions{DCMI: trimVersionBuffer(v.DCMI), Driver: trimVersionBuffer(v.Driver)}, wrap("driver_version", rc2)
}
