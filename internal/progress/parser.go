package progress

import (
	"bufio"
	"bytes"
	"io"
	"strconv"
	"sync"
	"time"
)

// State holds the current processing state dynamically updated from FFmpeg progress output.
// It is protected by an RWMutex for safe concurrent reads during terminal rendering.
type State struct {
	processedSeconds float64
	durationSeconds  float64
	instantSpeed     float64
	avgSpeed         float64
	bitrate          string // Kbits/s as string to preserve format, or parsed
	startTime        time.Time
	finished         bool
	exitCode         int
	mu               sync.RWMutex
}

// StateSnapshot is an immutable, mutex-free copy of State for safe concurrent reads.
type StateSnapshot struct {
	ProcessedSeconds float64
	DurationSeconds  float64
	InstantSpeed     float64
	AvgSpeed         float64
	Bitrate          string
	StartTime        time.Time
	Finished         bool
	ExitCode         int
}

// Update executes a thread-safe modification of the active progress state.
// The callback f runs while holding the write lock. The callback MUST NOT call
// Snapshot, Update, or any other method that acquires s.mu to avoid deadlock.
func (s *State) Update(f func(*State)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f(s)
}

// Snapshot returns an immutable copy of the current state.
func (s *State) Snapshot() StateSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return StateSnapshot{
		ProcessedSeconds: s.processedSeconds,
		DurationSeconds:  s.durationSeconds,
		InstantSpeed:     s.instantSpeed,
		AvgSpeed:         s.avgSpeed,
		Bitrate:          s.bitrate,
		StartTime:        s.startTime,
		Finished:         s.finished,
		ExitCode:         s.exitCode,
	}
}

// SetDurationSeconds sets the duration.
func (s *State) SetDurationSeconds(d float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.durationSeconds = d
}

// SetStartTime sets the start time.
func (s *State) SetStartTime(t time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.startTime = t
}

// InitExitCode sets the initial exit code.
func (s *State) InitExitCode(code int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.exitCode = code
}

// Finish marks the progress as finished and records the exit code safely.
func (s *State) Finish(exitCode int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.finished = true
	s.exitCode = exitCode
}

// SetForTest allows test packages to inject a complete state payload.
func (s *State) SetForTest(snap StateSnapshot) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.processedSeconds = snap.ProcessedSeconds
	s.durationSeconds = snap.DurationSeconds
	s.instantSpeed = snap.InstantSpeed
	s.avgSpeed = snap.AvgSpeed
	s.bitrate = snap.Bitrate
	s.startTime = snap.StartTime
	s.finished = snap.Finished
	s.exitCode = snap.ExitCode
}

// ParseProgress continuously consumes FFmpeg stdout from the explicit `progress pipe:1` interface.
// It parses frame metadata concurrently, batching key-value pairs into chunks between `progress`
// delimiters to minimize RW-Lock saturation on the main progress state machine.
func ParseProgress(r io.Reader, state *State, ema *EMA) error {
	scanner := bufio.NewScanner(r)
	// Provide a normal 64KB buffer for line-oriented input
	buf := make([]byte, 64*1024)
	scanner.Buffer(buf, 64*1024)

	var (
		frameProcessedSeconds float64
		hasProcessedSeconds   bool

		frameInstantSpeed float64
		hasInstantSpeed   bool

		frameAvgSpeed float64
		hasAvgSpeed   bool

		frameBitrate string
		hasBitrate   bool

		frameFinished bool
		hasUpdates    bool
	)

	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}

		idx := bytes.IndexByte(line, '=')
		if idx == -1 {
			continue
		}

		key := bytes.TrimSpace(line[:idx])
		value := bytes.TrimSpace(line[idx+1:])

		// Convert value to string immediately only when necessary, or rely on unsafe/zero-alloc
		// However, for strict safety, we construct lightweight strings or use byte parsing.
		// Since we only match a few exact keys, byte slice comparison is fastest.

		if bytes.Equal(key, []byte("out_time_ms")) {
			// Despite the field name, FFmpeg's -progress output reports
			// out_time_ms in microseconds, not milliseconds.
			// strconv.ParseFloat(string(value)) is optimized by compiler to avoid allocation internally
			us, err := strconv.ParseFloat(string(value), 64)
			if err == nil {
				frameProcessedSeconds = us / 1_000_000.0
				hasProcessedSeconds = true
				hasUpdates = true
			}
		} else if bytes.Equal(key, []byte("speed")) {
			// value is like "1.73x"
			valLen := len(value)
			if valLen > 0 && value[valLen-1] == 'x' {
				value = value[:valLen-1]
			}
			speed, err := strconv.ParseFloat(string(value), 64)
			if err == nil {
				frameInstantSpeed = speed
				hasInstantSpeed = true
				if speed > 0.05 {
					avg := ema.Add(speed)
					frameAvgSpeed = avg
					hasAvgSpeed = true
				}
				hasUpdates = true
			}
		} else if bytes.Equal(key, []byte("bitrate")) {
			// Actually allocate string here since state stores persistent string
			frameBitrate = string(value)
			hasBitrate = true
			hasUpdates = true
		} else if bytes.Equal(key, []byte("progress")) {
			if bytes.Equal(value, []byte("end")) {
				frameFinished = true
				hasUpdates = true
			}

			// End of frame chunk, safely batch update state via mutex lock
			if hasUpdates {
				state.Update(func(s *State) {
					if hasProcessedSeconds {
						s.processedSeconds = frameProcessedSeconds
					}
					if hasInstantSpeed {
						s.instantSpeed = frameInstantSpeed
					}
					if hasAvgSpeed {
						s.avgSpeed = frameAvgSpeed
					}
					if hasBitrate {
						s.bitrate = frameBitrate
					}
					if frameFinished {
						s.finished = true
					}
				})

				// Reset frame chunks
				hasProcessedSeconds = false
				hasInstantSpeed = false
				hasAvgSpeed = false
				hasBitrate = false
				frameFinished = false
				hasUpdates = false
			}
		}
	}

	return scanner.Err()
}
