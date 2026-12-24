package dcmi

import "testing"

func TestABI(t *testing.T) {
	sizes := currentABISizes()
	if sizes.ECC != 28 || sizes.HBM != 32 || sizes.PortStats != 520 {
		t.Fatalf("unexpected ABI sizes: %+v", sizes)
	}
}
