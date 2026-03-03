package ffprobe

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// HelperProcess pattern: test acts as the mock command when GO_WANT_HELPER_PROCESS is set
func TestHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}

	// Read what the mock is supposed to do
	mockScenario := os.Getenv("GO_MOCK_FFPROBE_SCENARIO")

	switch mockScenario {
	case "success_json":
		// Check that the expected args are present
		args := strings.Join(os.Args, " ")
		if !strings.Contains(args, "-show_entries format=duration") {
			fmt.Fprintf(os.Stderr, "Missing required args")
			os.Exit(1)
		}
		fmt.Fprint(os.Stdout, "123.456\n")
		os.Exit(0)
	case "na_duration":
		fmt.Fprint(os.Stdout, "N/A\n")
		os.Exit(0)
	case "empty_output":
		fmt.Fprint(os.Stdout, "")
		os.Exit(0)
	case "exec_fail":
		os.Exit(1)
	default:
		os.Exit(1)
	}
}

// overrideExec modifies exec.CommandContext to call our test binary instead.
func overrideExec(scenario string) func() {
	origExecContext := execCommandContext
	execCommandContext = func(ctx context.Context, command string, args ...string) *exec.Cmd {
		cs := []string{"-test.run=TestHelperProcess", "--", command}
		cs = append(cs, args...)
		cmd := exec.CommandContext(ctx, os.Args[0], cs...)
		cmd.Env = []string{
			"GO_WANT_HELPER_PROCESS=1",
			"GO_MOCK_FFPROBE_SCENARIO=" + scenario,
		}
		return cmd
	}
	return func() { execCommandContext = origExecContext }
}

func TestProbeDuration(t *testing.T) {
	tests := []struct {
		name          string
		scenario      string
		expectedSecs  float64
		expectedError bool
	}{
		{"Valid duration parsed", "success_json", 123.456, false},
		{"N/A duration handled gracefully", "na_duration", 0, false},
		{"Empty output handled gracefully", "empty_output", 0, false},
		{"Exec fail returns unknown duration", "exec_fail", 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cleanup := overrideExec(tt.scenario)
			defer cleanup()

			duration, err := ProbeDuration(context.Background(), "mockprobe", "mock.mp4")

			if (err != nil) != tt.expectedError {
				t.Fatalf("expected error: %v, got %v", tt.expectedError, err)
			}
			if duration != tt.expectedSecs {
				t.Errorf("expected %v seconds, got %v", tt.expectedSecs, duration)
			}
		})
	}
}
