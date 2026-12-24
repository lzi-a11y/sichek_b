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
package hccn

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type LinkInfo struct {
	Device, UDie, Port, SpeedAbilityGbps int
	PortType, LinkStatus, MediaType      string
}
type DevInfo struct {
	Device int
	Ports  []LinkInfo
}
type SpeedInfo struct {
	Device, UDie, Port, SpeedGbps, CapWidth, Width int
	Status                                         string
}
type VersionInfo struct{ Driver, Firmware string }
type Runner interface {
	DevInfo(context.Context, int) (DevInfo, error)
	Speed(context.Context, int, int, int) (SpeedInfo, error)
	Version(context.Context, int) (VersionInfo, error)
}
type ExecRunner struct {
	Path    string
	Timeout time.Duration
	sem     chan struct{}
}

func NewRunner(path string, timeout time.Duration, maxParallel int) *ExecRunner {
	if path == "" {
		path = os.Getenv("SICHEK_ASCEND_HCCN_PATH")
	}
	if path == "" {
		path = "/usr/local/Ascend/driver/tools/hccn_tool"
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	if maxParallel <= 0 {
		maxParallel = 32
	}
	return &ExecRunner{Path: path, Timeout: timeout, sem: make(chan struct{}, maxParallel)}
}
func (r *ExecRunner) DevInfo(ctx context.Context, device int) (DevInfo, error) {
	out, err := r.run(ctx, "-g", "-dev_info", "-i", strconv.Itoa(device))
	if err != nil {
		return DevInfo{}, err
	}
	ports, err := parseDevInfo(out, device)
	return DevInfo{Device: device, Ports: ports}, err
}
func (r *ExecRunner) Speed(ctx context.Context, device, udie, port int) (SpeedInfo, error) {
	out, err := r.run(ctx, "-g", "-speed", "-i", strconv.Itoa(device), "-u", strconv.Itoa(udie), "-p", strconv.Itoa(port))
	if err != nil {
		return SpeedInfo{}, err
	}
	return parseSpeed(out, device, udie, port)
}
func (r *ExecRunner) Version(ctx context.Context, device int) (VersionInfo, error) {
	out, err := r.run(ctx, "-g", "-version", "-i", strconv.Itoa(device))
	if err != nil {
		return VersionInfo{}, err
	}
	return parseVersion(out), nil
}
func (r *ExecRunner) run(parent context.Context, args ...string) ([]byte, error) {
	select {
	case r.sem <- struct{}{}:
		defer func() { <-r.sem }()
	case <-parent.Done():
		return nil, parent.Err()
	}
	ctx, cancel := context.WithTimeout(parent, r.Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, r.Path, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = 500 * time.Millisecond
	out, err := cmd.CombinedOutput()
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("hccn_tool %v: %w", args, ctx.Err())
		}
		return nil, fmt.Errorf("hccn_tool %v: %w: %s", args, err, strings.TrimSpace(string(out)))
	}
	text := string(out)
	if strings.Contains(text, "Other_Error") || strings.Contains(text, "Invalid input") || strings.Contains(text, "Unsupported operation") {
		return nil, fmt.Errorf("hccn_tool %v returned error: %s", args, strings.TrimSpace(text))
	}
	return out, nil
}
func parseVersion(data []byte) VersionInfo {
	var v VersionInfo
	for _, line := range strings.Split(string(data), "\n") {
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(parts[0]))
		value := strings.TrimSpace(parts[1])
		if strings.Contains(key, "driver") && strings.Contains(key, "version") {
			v.Driver = value
		}
		if strings.Contains(key, "firmware") && strings.Contains(key, "version") {
			v.Firmware = value
		}
	}
	return v
}
