package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/shubhajit07/ffeta/internal/ffmpeg"
	"github.com/shubhajit07/ffeta/internal/ffprobe"
	"github.com/shubhajit07/ffeta/internal/progress"
	"github.com/shubhajit07/ffeta/internal/render"
	"github.com/shubhajit07/ffeta/internal/summary"
	"github.com/spf13/cobra"
)

// version is set at build time via ldflags:
//
//	go build -ldflags="-X main.version=1.2.3"
var version = "v0.0.1"

// config holds all CLI-level configuration for ffeta.
type config struct {
	hourlyRate  float64
	alpha       float64
	jsonSummary bool
	noProgress  bool
	quiet       bool
	versionFlag bool
	ffprobePath string
}

func main() {
	os.Exit(run())
}

func run() int {
	var cfg config

	rootCmd := &cobra.Command{
		Use:                "ffeta [flags] [--] ffmpeg [ffmpeg-flags]",
		Short:              "A lightweight CLI wrapper for ffmpeg with an ETA progress bar",
		DisableFlagParsing: false,
		SilenceUsage:       true,
	}

	rootCmd.Flags().Float64Var(&cfg.hourlyRate, "hourly-rate", 0.0, "Optional compute hourly rate (e.g., 0.42)")
	rootCmd.Flags().Float64Var(&cfg.alpha, "alpha", 0.2, "EMA smoothing factor (0 < alpha < 1)")
	rootCmd.Flags().BoolVar(&cfg.jsonSummary, "json-summary", false, "Output JSON summary on completion")
	rootCmd.Flags().BoolVar(&cfg.noProgress, "no-progress", false, "Disable interactive progress bar")
	rootCmd.Flags().BoolVar(&cfg.quiet, "quiet", false, "Suppress non-essential logs")
	rootCmd.Flags().BoolVar(&cfg.versionFlag, "version", false, "Print version")
	rootCmd.Flags().StringVar(&cfg.ffprobePath, "ffprobe-path", "ffprobe", "Custom path to ffprobe exec")

	args := os.Args[1:]

	// Locate `--` or `<path>/ffmpeg` to split ffeta args from ffmpeg args.
	splitIdx, ffmpegCommandPath := splitArgs(args)

	appArgs := args
	var ffmpegArgs []string

	if splitIdx != -1 {
		appArgs = args[:splitIdx]
		if args[splitIdx] == "--" {
			ffmpegArgs = args[splitIdx+1:]
		} else {
			ffmpegArgs = args[splitIdx:] // includes `ffmpeg`
		}
	}

	// If `ffmpeg` (or its path variant) was the first word in ffmpegArgs, strip it.
	if len(ffmpegArgs) > 0 && isFFmpegBinary(ffmpegArgs[0]) {
		ffmpegArgs = ffmpegArgs[1:]
	}

	rootCmd.SetArgs(appArgs)

	var exitCode int

	rootCmd.RunE = func(cmd *cobra.Command, _ []string) error {
		if cfg.versionFlag {
			fmt.Printf("ffeta version %s\n", version)
			return nil
		}

		if len(ffmpegArgs) == 0 && ffmpegCommandPath == "" {
			return cmd.Help()
		}

		if cfg.alpha <= 0 || cfg.alpha >= 1 {
			return fmt.Errorf("--alpha must be in range (0, 1), got %v", cfg.alpha)
		}

		exitCode = runFfetaCore(cfg, ffmpegCommandPath, ffmpegArgs)
		if exitCode != 0 {
			return fmt.Errorf("ffmpeg exited with code %d", exitCode)
		}
		return nil
	}

	if err := rootCmd.Execute(); err != nil {
		if exitCode != 0 {
			return exitCode
		}
		return 1
	}
	return exitCode
}

// splitArgs locates the boundary between ffeta flags and the ffmpeg command.
// It returns the split index and the ffmpeg binary path (if found).
func splitArgs(args []string) (int, string) {
	for i, arg := range args {
		if arg == "--" {
			var cmdPath string
			if i+1 < len(args) {
				cmdPath = args[i+1]
			}
			return i, cmdPath
		}
		if isFFmpegBinary(arg) {
			return i, arg
		}
	}
	return -1, ""
}

// isFFmpegBinary reports whether arg is an ffmpeg binary reference,
// using filepath.Base to avoid false positives on strings that merely end with "ffmpeg".
func isFFmpegBinary(arg string) bool {
	return filepath.Base(arg) == "ffmpeg"
}

func runFfetaCore(cfg config, ffmpegCommandPath string, ffmpegArgs []string) (exitCode int) {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(os.Stderr, "ffeta panicked: %v\n", r)
			exitCode = 1
		}
	}()

	// Resolve ffmpeg binary path
	if ffmpegCommandPath == "" {
		ffmpegCommandPath = "ffmpeg"
	}
	if _, err := exec.LookPath(ffmpegCommandPath); err != nil {
		fmt.Fprintf(os.Stderr, "ffmpeg binary not found: %v\n", err)
		return 127
	}

	// Check for conflicting user-provided flags
	for _, arg := range ffmpegArgs {
		if arg == "-progress" {
			fmt.Fprintln(os.Stderr, "warning: user-supplied -progress flag will conflict with ffeta's internal -progress pipe:1")
			break
		}
	}

	// 1. Find input file to probe
	var inputPath string
	for i, arg := range ffmpegArgs {
		if arg == "-i" && i+1 < len(ffmpegArgs) {
			inputPath = ffmpegArgs[i+1]
			break
		}
	}

	// 2. Probe duration
	duration := 0.0
	if inputPath != "" && !strings.HasPrefix(inputPath, "pipe:") {
		probeCtx, probeCancel := context.WithTimeout(ctx, 30*time.Second)
		d, err := ffprobe.ProbeDuration(probeCtx, cfg.ffprobePath, inputPath)
		probeCancel()

		if err != nil {
			fmt.Fprintf(os.Stderr, "warning: ffprobe failed: %v (progress bar will use indeterminate mode)\n", err)
		}
		duration = d
	}

	// 3. Initialize state (exitCode = -1 distinguishes "not started" from "success = 0")
	state := &progress.State{}
	state.SetDurationSeconds(duration)
	state.SetStartTime(time.Now())
	state.InitExitCode(-1)

	// 4. Create EMA smoother with user-specified alpha
	ema := progress.NewEMA(cfg.alpha)

	// 5. Start renderer
	p := render.Run(ctx, state, cfg.hourlyRate, cfg.noProgress || cfg.quiet)

	// 6. Execute FFmpeg
	err := ffmpeg.Run(ctx, ffmpegCommandPath, ffmpegArgs, state, ema, p, cfg.noProgress || cfg.quiet)

	// 7. Wait for renderer to flush
	if p != nil {
		p.Wait()
	}

	// 8. Print Summary
	if cfg.jsonSummary {
		if !cfg.quiet && !cfg.noProgress {
			fmt.Println()
		}
		if summaryErr := summary.PrintJSON(os.Stdout, state, cfg.hourlyRate); summaryErr != nil {
			fmt.Fprintf(os.Stderr, "failed to print summary: %v\n", summaryErr)
		}
	} else if err != nil && !cfg.quiet {
		fmt.Fprintf(os.Stderr, "ffmpeg exited with error: %v\n", err)
	}

	return state.Snapshot().ExitCode
}
