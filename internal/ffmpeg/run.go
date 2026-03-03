package ffmpeg

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"

	"github.com/shubhajit07/ffeta/internal/progress"
	"github.com/vbauerster/mpb/v8"
)

// execCommandContext is overridden in tests. Tests that modify this variable must not use t.Parallel().
var execCommandContext = exec.CommandContext

// Run executes the ffmpeg command.
// It injects `-progress pipe:1` and parses progress over stdout.
// Stderr is passed through to the terminal, unless an active progress bar intercepts it.
func Run(ctx context.Context, ffmpegPath string, args []string, state *progress.State, ema *progress.EMA, p *mpb.Progress, disableProgress bool) error {
	var cmdArgs []string

	if ffmpegPath == "" {
		ffmpegPath = "ffmpeg"
	}

	// Prepend some default flags, assuming user didn't provide conflicting ones
	cmdArgs = append(cmdArgs, "-hide_banner", "-nostats", "-progress", "pipe:1")
	cmdArgs = append(cmdArgs, args...)

	cmd := execCommandContext(ctx, ffmpegPath, cmdArgs...)

	// Route user interaction safely to TTY
	cmd.Stdin = os.Stdin

	// Render native initialization logs to standard err
	if p != nil && !disableProgress {
		cmd.Stderr = p
	} else {
		cmd.Stderr = os.Stderr
	}

	// Create a pipe for stdout where -progress pipe:1 will write
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("failed to create stdout pipe: %w", err)
	}

	cmd.Cancel = func() error {
		if cmd.Process != nil {
			return cmd.Process.Signal(os.Interrupt)
		}
		return nil
	}
	cmd.WaitDelay = 10 * time.Second

	// Determine exit code
	exitCode := 0
	defer func() {
		// Record final state. Deferring guarantees this runs even if an early return happens
		// before cmd.Wait() (e.g., cmd.Start() fails).
		state.Finish(exitCode)
	}()

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("ffmpeg failed to start: %w", err)
	}

	// Parse progress concurrently
	parserErrChan := make(chan error, 1)
	go func() {
		// Read directly from the pipe
		err := progress.ParseProgress(stdout, state, ema)
		parserErrChan <- err
	}()

	// Wait for process to exit
	err = cmd.Wait()

	if err != nil {
		var exitError *exec.ExitError
		if errors.As(err, &exitError) {
			exitCode = exitError.ExitCode()
		} else {
			exitCode = 1 // Generic error
		}
	}

	// Wait for parser to finish (it will finish when stdout closes)
	parserErr := <-parserErrChan

	if err != nil {
		return err // Return the actual execution error to preserve exit code upstream
	}
	if parserErr != nil && !errors.Is(parserErr, io.EOF) {
		return fmt.Errorf("progress parser error: %w", parserErr)
	}

	return nil
}
