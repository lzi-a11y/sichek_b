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
	got, err := parseSpeed([]byte("NPU | UDie | Port | Speed | Cap | Width | Status |\n| 0 | 1 | 2 | 400 G | X4 | X4 | normal |"))
	require.NoError(t, err)
	require.Equal(t, SpeedInfo{Device: 0, UDie: 1, Port: 2, SpeedGbps: 400, CapWidth: 4, Width: 4, Status: "normal"}, got)
	_, err = parseDevInfo([]byte("Other_Error: Please collect logs and contact Huawei engineers."), 0)
	require.Error(t, err)
	_, err = parseDevInfo([]byte("Invalid input"), 0)
	require.Error(t, err)
}

func TestParseSpeedSkipsRenderedTableHeader(t *testing.T) {
	data := []byte("+-----+------+------+-------+-----+-------+--------+\n| NPU | UDie | Port | Speed | Cap | Width | Status |\n+-----+------+------+-------+-----+-------+--------+\n| 0   | 1    | 0    | 400 G | X4  | X4    | normal |\n+-----+------+------+-------+-----+-------+--------+\n")
	got, err := parseSpeed(data)
	require.NoError(t, err)
	require.Equal(t, SpeedInfo{Device: 0, UDie: 1, Port: 0, SpeedGbps: 400, CapWidth: 4, Width: 4, Status: "normal"}, got)
}
