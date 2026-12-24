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
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseDevInfoReadsOnlyLinkTable(t *testing.T) {
	out := `UDie ID | Port ID | Speed Ability(Gbps) | Port Type | Link Status | Media Type |
| 1 | 0 | 400 | UB | UP | Electrical |
| 0 | 1 | 400 | UB | DOWN | Electrical |
IP Address | EID |
| 10.0.0.1 | 0 |
`
	got, err := parseDevInfo([]byte(out), 0)
	require.NoError(t, err)
	require.Equal(t, []LinkInfo{{Device: 0, UDie: 1, Port: 0, SpeedAbilityGbps: 400, PortType: "UB", LinkStatus: "UP", MediaType: "Electrical"}, {Device: 0, UDie: 0, Port: 1, SpeedAbilityGbps: 400, PortType: "UB", LinkStatus: "DOWN", MediaType: "Electrical"}}, got)
}

func TestParseSpeedAndToolErrors(t *testing.T) {
	got, err := parseSpeed([]byte("NPU | UDie | Port | Speed | Cap | Width | Status |\n| 0 | 1 | 2 | 400 G | X4 | X4 | normal |"), 0, 1, 2)
	require.NoError(t, err)
	require.Equal(t, SpeedInfo{Device: 0, UDie: 1, Port: 2, SpeedGbps: 400, CapWidth: 4, Width: 4, Status: "normal"}, got)
	_, err = parseDevInfo([]byte("Other_Error: Please collect logs and contact Huawei engineers."), 0)
	require.Error(t, err)
	_, err = parseDevInfo([]byte("Invalid input"), 0)
	require.Error(t, err)
}

func TestParseSpeedSkipsRenderedTableHeader(t *testing.T) {
	data := []byte("+-----+------+------+-------+-----+-------+--------+\n| NPU | UDie | Port | Speed | Cap | Width | Status |\n+-----+------+------+-------+-----+-------+--------+\n| 0   | 1    | 0    | 400 G | X4  | X4    | normal |\n+-----+------+------+-------+-----+-------+--------+\n")
	got, err := parseSpeed(data, 0, 1, 0)
	require.NoError(t, err)
	require.Equal(t, SpeedInfo{Device: 0, UDie: 1, Port: 0, SpeedGbps: 400, CapWidth: 4, Width: 4, Status: "normal"}, got)
}

func TestParseSpeedMatchesRequestedPortAmongMultipleRows(t *testing.T) {
	data := []byte("+-----+------+------+-------+-----+-------+--------+\n| NPU | UDie | Port | Speed | Cap | Width | Status |\n+-----+------+------+-------+-----+-------+--------+\n| 0   | 0    | 1    | 200 G | X2  | X2    | normal |\n| 0   | 1    | 3    | 400 G | X4  | X8    | degraded |\n| 0   | 1    | 4    | 100 G | X1  | X4    | normal |\n+-----+------+------+-------+-----+-------+--------+\n")
	got, err := parseSpeed(data, 0, 1, 3)
	require.NoError(t, err)
	require.Equal(t, SpeedInfo{Device: 0, UDie: 1, Port: 3, SpeedGbps: 400, CapWidth: 4, Width: 8, Status: "degraded"}, got)
}

func TestParseSpeedMismatchReturnsError(t *testing.T) {
	data := []byte("| NPU | UDie | Port | Speed | Cap | Width | Status |\n| 0   | 1    | 0    | 400 G | X4  | X4    | normal |\n")
	_, err := parseSpeed(data, 0, 1, 2)
	require.Error(t, err)
	_, err = parseSpeed(data, 1, 1, 0)
	require.Error(t, err)
	_, err = parseSpeed([]byte("Other_Error: Please collect logs and contact Huawei engineers."), 0, 0, 0)
	require.Error(t, err)
}
