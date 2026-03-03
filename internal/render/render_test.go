package render

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/shubhajit07/ffeta/internal/progress"
	"github.com/vbauerster/mpb/v8/decor"
)

func TestCustomCostDecorator(t *testing.T) {
	state := &progress.State{}
	state.SetForTest(progress.StateSnapshot{
		StartTime:       time.Now().Add(-1 * time.Hour), // 1 hour elapsed
		DurationSeconds: 7200,                           // 2 hours total
		AvgSpeed:        1.0,                            // Should take 2 hours
	})

	decorator := customCostDecorator(state, 0.50) // $0.50 per hour

	// mock decor.Statistics
	var stats decor.Statistics

	str, _ := decorator.Decor(stats)

	// Cost so far: 1 hour * 0.50 = 0.50
	// Predicted total: 2 hours / 1.0 = 2 hours = 1.00
	if !strings.Contains(str, "Cost: $0.5000 (est total $1.0000)") {
		t.Errorf("expected string to contain estimated cost, got %q", str)
	}

	// Test without known duration
	state2 := &progress.State{}
	state2.SetForTest(progress.StateSnapshot{
		StartTime: time.Now().Add(-1 * time.Hour), // 1 hour elapsed
	})

	decorator2 := customCostDecorator(state2, 0.50)
	str2, _ := decorator2.Decor(stats)

	if !strings.Contains(str2, "Cost: $0.5000") || strings.Contains(str2, "est total") {
		t.Errorf("expected string to only contain cost so far for unknown duration, got %q", str2)
	}

	// Test 0 hourly rate
	decorator3 := customCostDecorator(state, 0)
	str3, _ := decorator3.Decor(stats)
	if str3 != "" {
		t.Errorf("expected empty string for 0 hourly rate, got %q", str3)
	}
}

func TestRun_DisabledProgress(t *testing.T) {
	state := &progress.State{}
	state.SetForTest(progress.StateSnapshot{
		StartTime: time.Now(),
		Finished:  true,
		ExitCode:  0,
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Should not panic with disabled progress
	p := Run(ctx, state, 0, true)
	if p == nil {
		t.Fatal("expected non-nil progress container")
	}

	// Wait should complete without hanging
	p.Wait()
}

func TestRun_ContextCancellation(t *testing.T) {
	state := &progress.State{}
	state.SetForTest(progress.StateSnapshot{
		DurationSeconds: 100,
		StartTime:       time.Now(),
	})

	ctx, cancel := context.WithCancel(context.Background())

	p := Run(ctx, state, 0, true)
	if p == nil {
		t.Fatal("expected non-nil progress container")
	}

	// Cancel context to trigger goroutine cleanup
	cancel()

	// Wait should complete within a reasonable time
	done := make(chan struct{})
	go func() {
		p.Wait()
		close(done)
	}()

	select {
	case <-done:
		// Success — goroutine cleaned up
	case <-time.After(5 * time.Second):
		t.Fatal("p.Wait() did not return after context cancellation — possible goroutine leak")
	}
}

func TestRun_IndeterminateMode(t *testing.T) {
	// DurationSeconds = 0 triggers the indeterminate spinner path
	state := &progress.State{}
	state.SetForTest(progress.StateSnapshot{
		StartTime: time.Now(),
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	p := Run(ctx, state, 0, true)
	if p == nil {
		t.Fatal("expected non-nil progress container")
	}

	// Signal completion
	state.SetForTest(progress.StateSnapshot{
		StartTime: time.Now(),
		Finished:  true,
		ExitCode:  0,
	})

	done := make(chan struct{})
	go func() {
		p.Wait()
		close(done)
	}()

	select {
	case <-done:
		// Success
	case <-time.After(5 * time.Second):
		t.Fatal("p.Wait() did not return for indeterminate mode — possible goroutine leak")
	}
}

func TestEtaDecorator(t *testing.T) {
	state := &progress.State{}
	state.SetForTest(progress.StateSnapshot{
		StartTime:        time.Now(),
		DurationSeconds:  100,
		ProcessedSeconds: 50,
		AvgSpeed:         1.0,
	})

	d := etaDecorator(state)
	var stats decor.Statistics
	str, _ := d.Decor(stats)

	// 50 seconds remaining at 1x speed = 00:00:50
	if str != "00:00:50" {
		t.Errorf("expected ETA 00:00:50, got %q", str)
	}
}

func TestEtaDecorator_NoSpeed(t *testing.T) {
	state := &progress.State{}
	state.SetForTest(progress.StateSnapshot{
		StartTime: time.Now(),
	})

	d := etaDecorator(state)
	var stats decor.Statistics
	str, _ := d.Decor(stats)

	if str != "--:--:--" {
		t.Errorf("expected placeholder ETA, got %q", str)
	}
}

func TestSpeedDecorator(t *testing.T) {
	state := &progress.State{}
	state.SetForTest(progress.StateSnapshot{
		StartTime: time.Now(),
		AvgSpeed:  2.5,
	})

	d := speedDecorator(state)
	var stats decor.Statistics
	str, _ := d.Decor(stats)

	if str != "2.50x" {
		t.Errorf("expected speed 2.50x, got %q", str)
	}
}
