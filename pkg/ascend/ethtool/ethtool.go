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
package ethtool

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func ParseStats(data []byte) (map[string]uint64, error) {
	out := map[string]uint64{}
	seen := false
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || !strings.Contains(line, ":") {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		name := strings.TrimSpace(parts[0])
		valueText := strings.TrimSpace(parts[1])
		if valueText == "" {
			continue
		}
		value, err := strconv.ParseUint(valueText, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("parse ethtool stat %q: %w", line, err)
		}
		seen = true
		lower := strings.ToLower(name)
		if strings.Contains(lower, "crc") || strings.Contains(lower, "err") || strings.Contains(lower, "drop") || strings.Contains(lower, "pause") || strings.Contains(lower, "pfc") || strings.Contains(lower, "discard") || strings.Contains(lower, "fifo") || strings.Contains(lower, "miss") || strings.Contains(lower, "timeout") || strings.Contains(lower, "reset") || strings.Contains(lower, "flap") || strings.Contains(lower, "down") {
			out[name] = value
		}
	}
	if !seen {
		return nil, fmt.Errorf("ethtool stats output has no counters")
	}
	return out, nil
}
func Collect(ctx context.Context, netdev string, timeout time.Duration) (map[string]uint64, error) {
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	run, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(run, "ethtool", "-S", netdev)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = 500 * time.Millisecond
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("ethtool -S %s: %w", netdev, err)
	}
	return ParseStats(out)
}
