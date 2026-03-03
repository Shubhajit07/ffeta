package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") == "1" {
		scenario := os.Getenv("GO_MOCK_SCENARIO")
		args := strings.Join(os.Args, " ")

		isFfprobe := strings.Contains(args, "-show_entries")

		if isFfprobe {
			if scenario == "success" {
				fmt.Fprint(os.Stdout, "123.456\n")
				os.Exit(0)
			} else if scenario == "fail" {
				os.Exit(1)
			}
			os.Exit(0)
		} else {
			// Mocking ffmpeg
			if scenario == "success" {
				fmt.Fprintln(os.Stdout, "out_time_ms=12345678")
				fmt.Fprintln(os.Stdout, "speed=1.5x")
				fmt.Fprintln(os.Stdout, "progress=end")
				time.Sleep(10 * time.Millisecond) // Let readers catch up
				os.Exit(0)
			} else if scenario == "fail" {
				os.Exit(1)
			}
			os.Exit(0)
		}
	}
	os.Exit(m.Run())
}

func TestRunFfetaCore(t *testing.T) {
	tests := []struct {
		name         string
		cfg          config
		ffmpegArgs   []string
		scenario     string
		expectedCode int
	}{
		{
			name:         "Success run",
			cfg:          config{alpha: 0.2, ffprobePath: os.Args[0], quiet: true}, // route ffprobe to test binary
			ffmpegArgs:   []string{"-i", "in.mp4", "out.mp4"},
			scenario:     "success",
			expectedCode: 0,
		},
		{
			name:         "Exec failure",
			cfg:          config{alpha: 0.2, ffprobePath: os.Args[0], quiet: true}, // point to test binary
			ffmpegArgs:   []string{"-i", "in.mp4", "out.mp4"},
			scenario:     "fail",
			expectedCode: 1, // falls back to generic 1 inside `run` when error is exit 1
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("GO_WANT_HELPER_PROCESS", "1")
			t.Setenv("GO_MOCK_SCENARIO", tt.scenario)

			// Execute natively
			code := runFfetaCore(tt.cfg, os.Args[0], tt.ffmpegArgs)
			if code != tt.expectedCode {
				t.Errorf("Expected exit code %d, got %d", tt.expectedCode, code)
			}
		})
	}
}

func TestSplitArgs(t *testing.T) {
	tests := []struct {
		args        []string
		expectedIdx int
		expectedCmd string
	}{
		{[]string{"--alpha", "0.2", "--", "ffmpeg", "-i", "in.mp4"}, 2, "ffmpeg"},
		{[]string{"--json-summary", "/usr/bin/ffmpeg", "-i", "in.mp4"}, 1, "/usr/bin/ffmpeg"},
		{[]string{"--alpha", "0.2"}, -1, ""}, // no ffmpeg found
	}

	for _, tt := range tests {
		idx, cmd := splitArgs(tt.args)
		if idx != tt.expectedIdx {
			t.Errorf("For %v expected idx %d, got %d", tt.args, tt.expectedIdx, idx)
		}
		if cmd != tt.expectedCmd {
			t.Errorf("For %v expected cmd %s, got %s", tt.args, tt.expectedCmd, cmd)
		}
	}
}
