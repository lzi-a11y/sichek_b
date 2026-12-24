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
