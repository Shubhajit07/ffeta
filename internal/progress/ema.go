package progress

// EMA tracks the Exponential Moving Average of a value.
// It is NOT thread-safe; all calls to Add and Valid must be made from a single goroutine.
// In ffeta, EMA is only accessed from the parser goroutine (via ParseProgress).
type EMA struct {
	alpha   float64
	value   float64
	samples int
	maxClip float64
}

// NewEMA returns a new EMA instance.
func NewEMA(alpha float64) *EMA {
	return &EMA{
		alpha:   alpha,
		maxClip: 20.0,
	}
}

// Add incorporates a new sample into the EMA.
// It ignores the first 3 samples for stabilization.
func (e *EMA) Add(sample float64) float64 {
	e.samples++

	// Clamp speed spikes above maxClip
	if sample > e.maxClip {
		sample = e.maxClip
	}

	if e.samples <= 3 {
		// Initialize EMA with the first valid sample
		if e.samples == 1 {
			e.value = sample
		} else {
			// Fast adaptation for the first few samples before full EMA kicks in
			e.value = (e.value + sample) / 2.0
		}
		return e.value
	}

	e.value = e.alpha*sample + (1-e.alpha)*e.value
	return e.value
}

// Valid returns true if enough samples have been collected.
func (e *EMA) Valid() bool {
	return e.samples > 3
}
