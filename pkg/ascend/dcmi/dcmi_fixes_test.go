package dcmi

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDecodeDeviceListRejectsNegativeAndOutOfRangeCounts(t *testing.T) {
	raw := make([]int32, 4)
	for i := range raw {
		raw[i] = int32(i)
	}
	tests := []struct {
		name     string
		n, rc    int
		max      int
		raw      []int32
		wantIDs  []int
		wantErr  string
		wantCode int
	}{
		{name: "negative count", n: -1, rc: 0, max: 256, wantErr: "device_list returned invalid count -1 (max 256)"},
		{name: "count exceeds max", n: 300, rc: 0, max: 256, wantErr: "device_list returned invalid count 300 (max 256)"},
		{name: "count exceeds buffer", n: 5, rc: 0, max: 4, wantErr: "device_list returned invalid count 5 (max 4)"},
		{name: "driver error propagated", n: 2, rc: -8008, max: 4, wantCode: -8008},
		{name: "valid rows", n: 2, rc: 0, max: 4, wantIDs: []int{0, 1}},
		{name: "zero rows", n: 0, rc: 0, max: 4, wantIDs: []int{}},
		{name: "count equals max", n: 4, rc: 0, max: 4, wantIDs: []int{0, 1, 2, 3}},
		{name: "max zero with zero count", n: 0, rc: 0, max: 0, raw: []int32{}, wantIDs: []int{}},
		{name: "max zero with positive count", n: 1, rc: 0, max: 0, raw: []int32{}, wantErr: "device_list returned invalid count 1 (max 0)"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := tc.raw
			if r == nil {
				r = raw
			}
			ids, err := decodeDeviceList(r, tc.n, tc.rc, tc.max)
			if tc.wantCode != 0 {
				var dcmiErr *Error
				require.ErrorAs(t, err, &dcmiErr)
				require.Equal(t, tc.wantCode, dcmiErr.Code)
				require.Nil(t, ids)
				return
			}
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
				require.Nil(t, ids)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantIDs, ids)
		})
	}
}

func TestCDeviceListRejectsNonPositiveMax(t *testing.T) {
	for _, max := range []int{0, -1} {
		ids, err := cDeviceList(max)
		require.Error(t, err)
		require.Nil(t, ids)
	}
}

func TestPortStatCounterNamesComeFromABI(t *testing.T) {
	require.Len(t, portStatCounterNames, 52)
	require.Equal(t, 52, portStatCounterCount())
	_, ok := cPortStatCounterName(52)
	require.False(t, ok)
	_, ok = cPortStatCounterName(-1)
	require.False(t, ok)

	seen := map[string]bool{}
	for _, name := range portStatCounterNames {
		require.NotEmpty(t, name)
		require.False(t, seen[name], "duplicate counter name %s", name)
		seen[name] = true
	}
	// Pin a few positions so an accidental reordering is caught by the test
	// suite even if the compile-time offset assertions are ever weakened.
	require.Equal(t, "ub_glb_ipv4_pkt_cnt_rx", portStatCounterNames[0])
	require.Equal(t, "drop_ind_cnt_rx", portStatCounterNames[9])
	require.Equal(t, "retry_req_sum", portStatCounterNames[37])
	require.Equal(t, "crc_error_sum", portStatCounterNames[39])
	require.Equal(t, "core_mib_rxpfcpkts", portStatCounterNames[42])
	require.Equal(t, "rxdma_icrc_err_cnt_queue_0", portStatCounterNames[48])
	require.Equal(t, "rxdma_icrc_err_cnt_queue_3", portStatCounterNames[51])
}

func TestDecodeDeviceListDriverErrorIsDcmiError(t *testing.T) {
	_, err := decodeDeviceList(nil, 0, -8255, 0)
	require.Error(t, err)
	var dcmiErr *Error
	require.True(t, errors.As(err, &dcmiErr))
	require.True(t, errors.Is(err, ErrUnsupported))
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
