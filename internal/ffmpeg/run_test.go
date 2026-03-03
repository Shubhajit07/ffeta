package ffmpeg

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/shubhajit07/ffeta/internal/progress"
)

// HelperProcess pattern
func TestHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}

	mockScenario := os.Getenv("GO_MOCK_FFMPEG_SCENARIO")

	switch mockScenario {
	case "success_progress":
		// Emit fake progress to stdout
		fmt.Fprintln(os.Stdout, "out_time_ms=12345678")
		fmt.Fprintln(os.Stdout, "speed=1.5x")
		fmt.Fprintln(os.Stdout, "progress=continue")
		fmt.Fprintln(os.Stdout, "out_time_ms=20000000")
		fmt.Fprintln(os.Stdout, "speed=2.0x")
		fmt.Fprintln(os.Stdout, "progress=end")

		// Wait a tiny bit just to let readers catch up if needed
		time.Sleep(10 * time.Millisecond)
		os.Exit(0)
	case "exec_fail":
		os.Exit(1)
	default:
		os.Exit(0)
	}
}

func overrideExec(scenario string) func() {
	origExecContext := execCommandContext
	execCommandContext = func(ctx context.Context, command string, args ...string) *exec.Cmd {
		cs := []string{"-test.run=TestHelperProcess", "--", command}
		cs = append(cs, args...)
		cmd := exec.CommandContext(ctx, os.Args[0], cs...)
		cmd.Env = []string{
			"GO_WANT_HELPER_PROCESS=1",
			"GO_MOCK_FFMPEG_SCENARIO=" + scenario,
		}
		return cmd
	}
	return func() { execCommandContext = origExecContext }
}

func TestRun(t *testing.T) {
	tests := []struct {
		name          string
		scenario      string
		expectedError bool
		checkState    func(*testing.T, *progress.State)
	}{
		{
			name:          "Success parsing progress",
			scenario:      "success_progress",
			expectedError: false,
			checkState: func(t *testing.T, s *progress.State) {
				snap := s.Snapshot()
				if !snap.Finished {
					t.Error("Expected state to be finished")
				}
				if snap.ExitCode != 0 {
					t.Errorf("Expected exit code 0, got %d", snap.ExitCode)
				}
				// 20000000us = 20.0s
				if snap.ProcessedSeconds != 20.0 {
					t.Errorf("Expected processed seconds 20.0, got %v", snap.ProcessedSeconds)
				}
			},
		},
		{
			name:          "Execution failure",
			scenario:      "exec_fail",
			expectedError: true,
			checkState: func(t *testing.T, s *progress.State) {
				snap := s.Snapshot()
				if !snap.Finished {
					t.Error("Expected state to be finished")
				}
				if snap.ExitCode != 1 {
					t.Errorf("Expected exit code 1, got %d", snap.ExitCode)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cleanup := overrideExec(tt.scenario)
			defer cleanup()

			state := &progress.State{}
			state.SetForTest(progress.StateSnapshot{
				StartTime: time.Now(),
			})

			err := Run(context.Background(), "mockffmpeg", []string{"-i", "in.mp4", "out.mp4"}, state, progress.NewEMA(0.2), nil, false)

			if (err != nil) != tt.expectedError {
				t.Fatalf("expected error: %v, got %v", tt.expectedError, err)
			}

			if tt.checkState != nil {
				tt.checkState(t, state)
			}
		})
	}
}
