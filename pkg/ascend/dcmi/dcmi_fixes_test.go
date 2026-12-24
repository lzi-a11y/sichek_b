package dcmi

import (
	"encoding/binary"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDecodeDeviceListRejectsNegativeAndOutOfRangeCounts(t *testing.T) {
	raw := make([]int32, 4)
	for i := range raw {
		raw[i] = int32(i)
	}
	tests := []struct {
		name    string
		n, rc   int
		max     int
		wantIDs []int
		wantRC  int
	}{
		{name: "negative count", n: -1, rc: 0, max: 256, wantIDs: nil, wantRC: -8001},
		{name: "count exceeds max", n: 300, rc: 0, max: 256, wantIDs: nil, wantRC: -8001},
		{name: "count exceeds buffer", n: 5, rc: 0, max: 4, wantIDs: nil, wantRC: -8001},
		{name: "driver error propagated", n: 2, rc: -8008, max: 4, wantIDs: nil, wantRC: -8008},
		{name: "valid rows", n: 2, rc: 0, max: 4, wantIDs: []int{0, 1}, wantRC: 0},
		{name: "zero rows", n: 0, rc: 0, max: 4, wantIDs: []int{}, wantRC: 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ids, rc := decodeDeviceList(raw, tc.n, tc.rc, tc.max)
			require.Equal(t, tc.wantRC, rc)
			if tc.wantIDs == nil {
				require.Nil(t, ids)
			} else {
				require.Equal(t, tc.wantIDs, ids)
			}
		})
	}
}

func TestPortStatCounterNamesMatchABI(t *testing.T) {
	require.Len(t, portStatCounterNames, 52)
	require.Equal(t, portStatCounterCount(), len(portStatCounterNames))
	seen := map[string]bool{}
	for _, name := range portStatCounterNames {
		require.NotEmpty(t, name)
		require.False(t, seen[name], "duplicate counter name %s", name)
		seen[name] = true
	}
	for _, required := range []string{
		"ub_glb_ipv4_pkt_cnt_rx",
		"drop_ind_cnt_rx",
		"retry_req_sum",
		"crc_error_sum",
		"core_mib_rxpfcpkts",
		"rxdma_icrc_err_cnt_queue_0",
		"rxdma_icrc_err_cnt_queue_3",
	} {
		require.True(t, seen[required], "missing counter %s", required)
	}
}

func TestDecodePortStatsReadsEveryCounter(t *testing.T) {
	raw := make([]byte, 520)
	// port_mode sits at offset 0, counters start at offset 8, eight bytes each.
	binary.LittleEndian.PutUint32(raw[0:4], 1)
	for i, name := range portStatCounterNames {
		off := 8 + i*8
		require.LessOrEqual(t, off+8, 424, "counter %s would overlap reserved", name)
		binary.LittleEndian.PutUint64(raw[off:off+8], uint64(i+1))
	}
	stats, err := decodePortStats(raw)
	require.NoError(t, err)
	require.Equal(t, 1, stats.Mode)
	require.Len(t, stats.Counters, 52)
	for i, name := range portStatCounterNames {
		require.Equal(t, uint64(i+1), stats.Counters[name], "counter %s", name)
	}
	require.Equal(t, stats.Counters["crc_error_sum"], stats.CRCErrorSum)
	require.Equal(t, stats.Counters["core_mib_rxpfcpkts"], stats.CoreMIBRxPFCPkts)
	require.Equal(t, stats.Counters["rxdma_icrc_err_cnt_queue_0"], stats.RXDMAICRCErrQueue0)
	require.NotContains(t, stats.Counters, "port_mode")
	require.NotContains(t, stats.Counters, "reserved")

	_, err = decodePortStats(raw[:519])
	require.Error(t, err)
}

func TestMockMultiUtilAndStatsCounters(t *testing.T) {
	m := &Mock{
		MultiUtilByID: map[int]UtilizationInfo{2: {AIC: 10, AIV: 20, AICore: 30, NPU: 40}},
		StatsByKey:    map[string]PortPktStats{"0/1/2": {Mode: 1, CRCErrorSum: 7}},
		StatsCountersByKey: map[string]map[string]uint64{
			"0/1/2": {"crc_error_sum": 7, "retry_req_sum": 3},
		},
	}
	u, err := m.MultiUtil(2)
	require.NoError(t, err)
	require.Equal(t, UtilizationInfo{AIC: 10, AIV: 20, AICore: 30, NPU: 40}, u)

	s, err := m.PortPktStats(0, 1, 2)
	require.NoError(t, err)
	require.Equal(t, 1, s.Mode)
	require.Equal(t, map[string]uint64{"crc_error_sum": 7, "retry_req_sum": 3}, s.Counters)

	other, err := m.PortPktStats(1, 0, 0)
	require.NoError(t, err)
	require.Nil(t, other.Counters)
}
