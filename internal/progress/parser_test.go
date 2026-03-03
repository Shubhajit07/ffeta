package progress

import (
	"strings"
	"testing"
	"time"
)

func TestParseProgress(t *testing.T) {
	input := `frame=123
fps=45.6
bitrate=2300.4kbits/s
out_time_ms=12345678
speed=1.73x
progress=continue
`
	state := &State{}
	state.SetForTest(StateSnapshot{
		StartTime: time.Now(),
	})
	ema := NewEMA(0.2)

	err := ParseProgress(strings.NewReader(input), state, ema)
	if err != nil {
		t.Fatalf("ParseProgress err = %v", err)
	}

	s := state.Snapshot()
	if s.ProcessedSeconds != 12.345678 {
		t.Errorf("expected ProcessedSeconds 12.345678, got %v", s.ProcessedSeconds)
	}
	if s.InstantSpeed != 1.73 {
		t.Errorf("expected InstantSpeed 1.73, got %v", s.InstantSpeed)
	}
	if s.Bitrate != "2300.4kbits/s" {
		t.Errorf("expected Bitrate '2300.4kbits/s', got %v", s.Bitrate)
	}
	if s.Finished {
		t.Error("expected Finished to be false")
	}
}

func TestParseProgress_End(t *testing.T) {
	input := `out_time_ms=60000000
speed=2.0x
progress=end
`
	state := &State{}
	state.SetForTest(StateSnapshot{
		StartTime: time.Now(),
	})
	ema := NewEMA(0.2)

	err := ParseProgress(strings.NewReader(input), state, ema)
	if err != nil {
		t.Fatalf("ParseProgress err = %v", err)
	}

	s := state.Snapshot()
	if !s.Finished {
		t.Error("expected Finished to be true after progress=end")
	}
	if s.ProcessedSeconds != 60.0 {
		t.Errorf("expected ProcessedSeconds 60.0, got %v", s.ProcessedSeconds)
	}
}

func TestParseProgress_MultipleChunks(t *testing.T) {
	input := `out_time_ms=10000000
speed=1.0x
progress=continue
out_time_ms=20000000
speed=1.5x
progress=continue
out_time_ms=30000000
speed=2.0x
progress=end
`
	state := &State{}
	state.SetForTest(StateSnapshot{
		StartTime: time.Now(),
	})
	ema := NewEMA(0.2)

	err := ParseProgress(strings.NewReader(input), state, ema)
	if err != nil {
		t.Fatalf("ParseProgress err = %v", err)
	}

	s := state.Snapshot()
	if !s.Finished {
		t.Error("expected Finished true after final progress=end")
	}
	if s.ProcessedSeconds != 30.0 {
		t.Errorf("expected ProcessedSeconds 30.0, got %v", s.ProcessedSeconds)
	}
}

func TestParseProgress_MalformedInput(t *testing.T) {
	input := `not a valid line
=missing_key
key_without_equals
out_time_ms=abc
speed=notanumber
progress=continue
`
	state := &State{}
	state.SetForTest(StateSnapshot{
		StartTime: time.Now(),
	})
	ema := NewEMA(0.2)

	// Should not error on malformed lines—just skip them
	err := ParseProgress(strings.NewReader(input), state, ema)
	if err != nil {
		t.Fatalf("ParseProgress err = %v", err)
	}

	s := state.Snapshot()
	if s.ProcessedSeconds != 0 {
		t.Errorf("expected ProcessedSeconds 0 for malformed input, got %v", s.ProcessedSeconds)
	}
	if s.Finished {
		t.Error("expected Finished to be false (progress=continue, not end)")
	}
}

func TestParseProgress_EmptyInput(t *testing.T) {
	state := &State{}
	state.SetForTest(StateSnapshot{
		StartTime: time.Now(),
	})
	ema := NewEMA(0.2)

	err := ParseProgress(strings.NewReader(""), state, ema)
	if err != nil {
		t.Fatalf("ParseProgress err = %v", err)
	}

	s := state.Snapshot()
	if s.ProcessedSeconds != 0 {
		t.Errorf("expected ProcessedSeconds 0, got %v", s.ProcessedSeconds)
	}
}

func TestParseProgress_WhitespaceLines(t *testing.T) {
	input := `
   
out_time_ms=5000000
speed=1.0x
   
progress=continue
`
	state := &State{}
	state.SetForTest(StateSnapshot{
		StartTime: time.Now(),
	})
	ema := NewEMA(0.2)

	err := ParseProgress(strings.NewReader(input), state, ema)
	if err != nil {
		t.Fatalf("ParseProgress err = %v", err)
	}

	s := state.Snapshot()
	if s.ProcessedSeconds != 5.0 {
		t.Errorf("expected ProcessedSeconds 5.0, got %v", s.ProcessedSeconds)
	}
}
