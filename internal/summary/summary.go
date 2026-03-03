package summary

import (
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/shubhajit07/ffeta/internal/progress"
)

// Summary holds the final execution statistics.
type Summary struct {
	DurationSeconds     float64 `json:"duration_seconds"`
	TotalRuntimeSeconds float64 `json:"total_runtime_seconds"`
	AverageSpeed        float64 `json:"average_speed"`
	FinalCost           float64 `json:"final_cost,omitempty"`
	ExitCode            int     `json:"exit_code"`
}

// PrintJSON writes the summary of the execution as a JSON object to the given writer.
func PrintJSON(w io.Writer, state *progress.State, hourlyRate float64) error {
	snap := state.Snapshot()

	runtime := time.Since(snap.StartTime).Seconds()

	cost := 0.0
	if hourlyRate > 0 {
		cost = hourlyRate * (runtime / 3600.0)
	}

	summary := Summary{
		DurationSeconds:     snap.DurationSeconds,
		TotalRuntimeSeconds: runtime,
		AverageSpeed:        snap.AvgSpeed,
		FinalCost:           cost,
		ExitCode:            snap.ExitCode,
	}

	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")

	if err := encoder.Encode(summary); err != nil {
		return fmt.Errorf("failed to encode summary: %w", err)
	}

	return nil
}
