package summary

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"github.com/shubhajit07/ffeta/internal/progress"
)

func TestPrintJSON(t *testing.T) {
	t.Run("basic output with hourly rate", func(t *testing.T) {
		state := &progress.State{}
		state.SetForTest(progress.StateSnapshot{
			StartTime:       time.Now().Add(-1 * time.Hour),
			DurationSeconds: 3600,
			AvgSpeed:        2.0,
			ExitCode:        0,
			Finished:        true,
		})

		var buf bytes.Buffer
		err := PrintJSON(&buf, state, 0.50)
		if err != nil {
			t.Fatalf("PrintJSON returned error: %v", err)
		}

		var result Summary
		if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
			t.Fatalf("failed to unmarshal output: %v", err)
		}

		if result.DurationSeconds != 3600 {
			t.Errorf("expected duration_seconds 3600, got %v", result.DurationSeconds)
		}
		if result.AverageSpeed != 2.0 {
			t.Errorf("expected average_speed 2.0, got %v", result.AverageSpeed)
		}
		if result.ExitCode != 0 {
			t.Errorf("expected exit_code 0, got %v", result.ExitCode)
		}
		if result.FinalCost <= 0 {
			t.Errorf("expected positive final_cost with hourly rate, got %v", result.FinalCost)
		}
		if result.TotalRuntimeSeconds <= 0 {
			t.Errorf("expected positive total_runtime_seconds, got %v", result.TotalRuntimeSeconds)
		}
	})

	t.Run("zero hourly rate omits cost", func(t *testing.T) {
		state := &progress.State{}
		state.SetForTest(progress.StateSnapshot{
			StartTime: time.Now(),
		})

		var buf bytes.Buffer
		err := PrintJSON(&buf, state, 0)
		if err != nil {
			t.Fatalf("PrintJSON returned error: %v", err)
		}

		// FinalCost should be 0, and omitted from JSON due to omitempty
		var raw map[string]interface{}
		if err := json.Unmarshal(buf.Bytes(), &raw); err != nil {
			t.Fatalf("failed to unmarshal: %v", err)
		}
		if _, exists := raw["final_cost"]; exists {
			t.Error("expected final_cost to be omitted when hourly rate is 0")
		}
	})

	t.Run("valid JSON structure", func(t *testing.T) {
		state := &progress.State{}
		state.SetForTest(progress.StateSnapshot{
			StartTime: time.Now(),
			ExitCode:  1,
		})

		var buf bytes.Buffer
		err := PrintJSON(&buf, state, 1.0)
		if err != nil {
			t.Fatalf("PrintJSON returned error: %v", err)
		}

		var result Summary
		if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
			t.Fatalf("output is not valid JSON: %v", err)
		}
		if result.ExitCode != 1 {
			t.Errorf("expected exit_code 1, got %d", result.ExitCode)
		}
	})
}
