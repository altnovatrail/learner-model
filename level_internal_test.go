package learnermodel

import "testing"

// With no uncertainty the band of a skill's level closes on its chance.
func TestLevelChancesWithNoUncertainty(t *testing.T) {
	chance, low, high := levelChances(3.1, 0, 2)
	if low != chance || high != chance {
		t.Errorf("low %v, chance %v, high %v: want all equal", low, chance, high)
	}
}
