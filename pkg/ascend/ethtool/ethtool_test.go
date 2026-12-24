package ethtool

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseStatsKeepsErrorCounters(t *testing.T) {
	out := []byte("NIC statistics:\n     rx_packets: 10\n     rx_crc_errors: 3\n     tx_pause: 4\n     rx_bytes: 20\n     reset_count: 2\n")
	got, err := ParseStats(out)
	require.NoError(t, err)
	require.Equal(t, map[string]uint64{"rx_crc_errors": 3, "tx_pause": 4, "reset_count": 2}, got)
}

func TestParseStatsRejectsMalformedOutput(t *testing.T) {
	_, err := ParseStats([]byte("NIC statistics:\n bad-value\n"))
	require.Error(t, err)
}
