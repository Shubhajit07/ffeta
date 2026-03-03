package progress

import (
	"math"
	"testing"
)

func TestEMA(t *testing.T) {
	ema := NewEMA(0.2)
	if ema.Valid() {
		t.Error("expected EMA to be invalid initially")
	}

	// First sample initializes
	v := ema.Add(1.5)
	if v != 1.5 {
		t.Errorf("expected 1.5, got %v", v)
	}
	if ema.Valid() {
		t.Error("expected EMA to be invalid with 1 sample")
	}

	// Second sample averages
	v = ema.Add(2.0)
	if v != 1.75 {
		t.Errorf("expected 1.75, got %v", v)
	}

	// Third sample
	ema.Add(2.5)
	if ema.Valid() {
		t.Error("expected EMA to be invalid with 3 samples")
	}

	// Fourth sample (starts full EMA)
	// prev=2.125, alpha=0.2, new=3.0 -> 0.2*3 + 0.8*2.125 = 0.6 + 1.7 = 2.3
	v = ema.Add(3.0)
	if !ema.Valid() {
		t.Error("expected EMA to be valid with 4 samples")
	}
	if math.Abs(v-2.3) > 0.001 {
		t.Errorf("expected ~2.3, got %v", v)
	}

	// Clamping
	v = ema.Add(50.0) // Clamped to 20.0
	// prev=2.3, new=20.0 -> 0.2*20 + 0.8*2.3 = 4.0 + 1.84 = 5.84
	if math.Abs(v-5.84) > 0.001 {
		t.Errorf("expected ~5.84, got %v", v)
	}
}
