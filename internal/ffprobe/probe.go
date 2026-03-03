package ffprobe

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// execCommandContext is overridden in tests. Tests that modify this variable must not use t.Parallel().
var execCommandContext = exec.CommandContext

// ProbeDuration extracts the duration of the media file using ffprobe.
// It returns 0 and nil error if the duration is unknown or missing.
func ProbeDuration(ctx context.Context, ffprobePath string, path string) (float64, error) {
	if ffprobePath == "" {
		ffprobePath = "ffprobe"
	}
	cmd := execCommandContext(ctx, ffprobePath,
		"-v", "quiet",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1",
		path,
	)

	output, err := cmd.Output()
	if err != nil {
		// If ffprobe fails (e.g., input is a pipe or network stream), log warning but don't fail hard
		return 0, fmt.Errorf("ffprobe failed: %w", err)
	}

	durationStr := strings.TrimSpace(string(output))
	if durationStr == "" || durationStr == "N/A" {
		return 0, nil
	}

	duration, err := strconv.ParseFloat(durationStr, 64)
	if err != nil {
		return 0, fmt.Errorf("failed to parse duration %q: %w", durationStr, err)
	}

	return duration, nil
}
