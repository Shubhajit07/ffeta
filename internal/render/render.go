package render

import (
	"context"
	"fmt"
	"math"
	"os"
	"runtime/debug"
	"time"

	"github.com/shubhajit07/ffeta/internal/progress"
	"github.com/vbauerster/mpb/v8"
	"github.com/vbauerster/mpb/v8/decor"
)

// Run starts the render loop using mpb, checking state every interval.
// The provided context is used to cancel the render goroutine if the caller exits early,
// preventing goroutine leaks when ffmpeg fails to start.
func Run(ctx context.Context, state *progress.State, hourlyRate float64, disableProgress bool) *mpb.Progress {
	var pOpts []mpb.ContainerOption

	// Check if stderr is a terminal (progress renders to stderr via mpb)
	fileInfo, _ := os.Stderr.Stat()
	isTerminal := (fileInfo.Mode() & os.ModeCharDevice) != 0

	if disableProgress || !isTerminal {
		pOpts = append(pOpts, mpb.WithOutput(nil))
	} else {
		pOpts = append(pOpts, mpb.WithWidth(80))
		pOpts = append(pOpts, mpb.WithRefreshRate(250*time.Millisecond))
	}

	p := mpb.New(pOpts...)

	s := state.Snapshot()

	if s.DurationSeconds > 0 {
		spacer, mainBar, statsBar, totalUs := setupDeterminateBars(p, state, hourlyRate, s.DurationSeconds)
		go func() {
			defer func() {
				if r := recover(); r != nil {
					fmt.Fprintf(os.Stderr, "render goroutine panicked: %v\n%s\n", r, debug.Stack())
				}
			}()
			loopDeterminate(ctx, spacer, mainBar, statsBar, totalUs, state)
		}()
	} else {
		spacer, mainBar, statsBar := setupIndeterminateSpinner(p, state, hourlyRate)
		go func() {
			defer func() {
				if r := recover(); r != nil {
					fmt.Fprintf(os.Stderr, "render goroutine panicked: %v\n%s\n", r, debug.Stack())
				}
			}()
			loopIndeterminate(ctx, spacer, mainBar, statsBar, state)
		}()
	}

	return p
}

func setupDeterminateBars(p *mpb.Progress, state *progress.State, hourlyRate float64, durationSec float64) (*mpb.Bar, *mpb.Bar, *mpb.Bar, int64) {
	totalUs := int64(durationSec * 1_000_000)

	spacer := p.New(totalUs, mpb.NopStyle(),
		mpb.BarFillerTrim(),
	)

	style := mpb.BarStyle().
		Lbound("╢").Filler("█").Tip("█").Padding("░").Rbound("╟")

	mainBar := p.New(totalUs, style,
		mpb.AppendDecorators(
			decor.Percentage(),
		),
	)

	statsBar := p.New(totalUs, mpb.NopStyle(),
		mpb.BarFillerTrim(),
		mpb.AppendDecorators(
			decor.Name(" ETA: "),
			etaDecorator(state),
			decor.Name(" Speed: "),
			speedDecorator(state),
			customCostDecorator(state, hourlyRate),
		),
	)

	return spacer, mainBar, statsBar, totalUs
}

func loopDeterminate(ctx context.Context, spacer, mainBar, statsBar *mpb.Bar, totalUs int64, state *progress.State) {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()

	var lastUs int64
	for {
		select {
		case <-ctx.Done():
			spacer.Abort(true)
			mainBar.Abort(true)
			statsBar.Abort(true)
			return
		case <-ticker.C:
			snap := state.Snapshot()

			currentUs := int64(snap.ProcessedSeconds * 1_000_000)
			deltaUs := currentUs - lastUs
			if deltaUs > 0 {
				spacer.IncrInt64(deltaUs)
				mainBar.IncrInt64(deltaUs)
				statsBar.IncrInt64(deltaUs)
				lastUs = currentUs
			}

			if snap.Finished {
				if snap.ExitCode == 0 {
					spacer.SetCurrent(totalUs)
					mainBar.SetCurrent(totalUs)
					statsBar.SetCurrent(totalUs)
				} else {
					spacer.Abort(true)
					mainBar.Abort(true)
					statsBar.Abort(true)
				}
				return
			}
		}
	}
}

func setupIndeterminateSpinner(p *mpb.Progress, state *progress.State, hourlyRate float64) (*mpb.Bar, *mpb.Bar, *mpb.Bar) {
	spacer := p.New(0, mpb.NopStyle(),
		mpb.BarFillerTrim(),
	)

	style := mpb.SpinnerStyle("⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏")
	mainBar := p.New(0, style,
		mpb.AppendDecorators(
			decor.Name(" Processing... "),
			decor.Elapsed(decor.ET_STYLE_GO),
		),
	)

	statsBar := p.New(0, mpb.NopStyle(),
		mpb.BarFillerTrim(),
		mpb.AppendDecorators(
			decor.Name(" Speed: "),
			speedDecorator(state),
			customCostDecorator(state, hourlyRate),
		),
	)

	return spacer, mainBar, statsBar
}

func loopIndeterminate(ctx context.Context, spacer, mainBar, statsBar *mpb.Bar, state *progress.State) {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			spacer.Abort(true)
			mainBar.Abort(true)
			statsBar.Abort(true)
			return
		case <-ticker.C:
			snap := state.Snapshot()
			if snap.Finished {
				if snap.ExitCode == 0 {
					spacer.SetTotal(0, true)
					mainBar.SetTotal(0, true)
					statsBar.SetTotal(0, true)
				} else {
					spacer.Abort(true)
					mainBar.Abort(true)
					statsBar.Abort(true)
				}
				return
			}
		}
	}
}

// etaDecorator returns a decorator that displays the estimated time remaining.
func etaDecorator(state *progress.State) decor.Decorator {
	return decor.Any(func(st decor.Statistics) string {
		snap := state.Snapshot()
		if snap.AvgSpeed < 0.05 || snap.ProcessedSeconds == 0 {
			return "--:--:--"
		}
		rem := snap.DurationSeconds - snap.ProcessedSeconds
		etaSec := rem / snap.AvgSpeed
		if math.IsNaN(etaSec) || math.IsInf(etaSec, 0) || etaSec < 0 {
			return "--:--:--"
		}
		dur := time.Duration(etaSec) * time.Second
		return fmt.Sprintf("%02d:%02d:%02d", int(dur.Hours()), int(dur.Minutes())%60, int(dur.Seconds())%60)
	})
}

// speedDecorator returns a decorator that displays the EMA-smoothed encoding speed.
func speedDecorator(state *progress.State) decor.Decorator {
	return decor.Any(func(st decor.Statistics) string {
		snap := state.Snapshot()
		return fmt.Sprintf("%.2fx", snap.AvgSpeed)
	})
}

func customCostDecorator(s *progress.State, hourlyRate float64) decor.Decorator {
	return decor.Any(func(st decor.Statistics) string {
		if hourlyRate <= 0 {
			return ""
		}
		snap := s.Snapshot()

		elapsedSec := time.Since(snap.StartTime).Seconds()
		costSoFar := hourlyRate * (elapsedSec / 3600.0)

		if snap.DurationSeconds > 0 && snap.AvgSpeed > 0.05 {
			predictedRuntime := snap.DurationSeconds / snap.AvgSpeed
			predictedCost := hourlyRate * (predictedRuntime / 3600.0)
			return fmt.Sprintf(" Cost: $%.4f (est total $%.4f)", costSoFar, predictedCost)
		}

		return fmt.Sprintf(" Cost: $%.4f", costSoFar)
	})
}
