# ffeta

`ffeta` is a lightweight CLI wrapper for `ffmpeg` that provides a clean, ETA-driven progress bar directly in your terminal. It works by parsing the native `-progress pipe:1` output from `ffmpeg` and applying an Exponential Moving Average (EMA) to produce a smooth, accurate time-remaining estimate.

## Features

- Determinate progress bar with percentage and ETA when media duration is known.
- Indeterminate spinner mode when duration cannot be probed (e.g., pipe inputs, network streams).
- EMA-smoothed speed reporting to eliminate jitter from instantaneous speed fluctuations.
- Optional compute cost estimation based on a user-specified hourly rate.
- JSON summary output for scripting and CI/CD integration.
- Graceful signal handling (SIGINT, SIGTERM) with proper FFmpeg child process teardown.

## Installation

### From Source (Go Install)

Requires Go 1.25 or later.

```bash
go install github.com/shubhajit07/ffeta/cmd/ffeta@latest
```

### Pre-built Binaries

Download the appropriate binary for your platform from the [Releases](https://github.com/shubhajit07/ffeta/releases) page. Binaries are provided for:

| Platform | Architecture |
|---|---|
| Linux | amd64, arm64, armv7 |
| macOS | amd64 (Intel), arm64 (Apple Silicon) |
| Windows | amd64, arm64 |
| FreeBSD | amd64 |
| Android (Termux) | arm64 |

After downloading, make the binary executable and move it to a directory in your `PATH`:

```bash
chmod +x ffeta-*
sudo mv ffeta-* /usr/local/bin/ffeta
```

### Prerequisites

`ffeta` requires `ffmpeg` and `ffprobe` to be installed and available in your system `PATH`.

## Usage

Use `ffeta` exactly as you would use `ffmpeg`. Prefix your standard commands:

```bash
ffeta ffmpeg -i input.mp4 -c:v libx264 -preset fast output.mp4
```

Use the `--` boundary marker to separate `ffeta` flags from `ffmpeg` flags:

```bash
ffeta --hourly-rate 0.85 -- ffmpeg -i input.mp4 -c:v libx265 out.mp4
```

### Command Line Flags

| Flag | Type | Default | Description |
|---|---|---|---|
| `--alpha` | `float` | `0.2` | EMA smoothing factor (0 < alpha < 1). Lower values produce a smoother, slower-reacting ETA. Higher values react faster to speed changes. |
| `--ffprobe-path` | `string` | `"ffprobe"` | Custom path to the `ffprobe` executable. |
| `--hourly-rate` | `float` | `0.0` | Compute hourly rate (e.g., `0.42`). When set, `ffeta` displays a running cost estimate and predicted total cost. |
| `--json-summary` | `bool` | `false` | Print a JSON summary on completion containing duration, runtime, average speed, cost, and exit code. |
| `--no-progress` | `bool` | `false` | Disable the interactive progress bar. FFmpeg stderr is passed through directly. |
| `--quiet` | `bool` | `false` | Suppress non-essential output. Combines with `--json-summary` for machine-readable output. |
| `--version` | `bool` | `false` | Print the version string and exit. |
| `-h`, `--help` | | | Print usage information. |

### Examples

**Basic transcoding with progress bar:**
```bash
ffeta ffmpeg -i source.mkv -c:v libx264 -crf 23 output.mp4
```

**Stream copy (remux) with cost tracking:**
```bash
ffeta --hourly-rate 1.25 -- ffmpeg -i source.ts -c copy output.mp4
```

**JSON summary for CI pipelines:**
```bash
ffeta --json-summary --quiet -- ffmpeg -i src.mp4 -c:v libx265 dest.mp4
```

Example JSON output:
```json
{
  "duration_seconds": 3600,
  "total_runtime_seconds": 1800,
  "average_speed": 2.0,
  "final_cost": 0.625,
  "exit_code": 0
}
```

## Releases

Releases are automated via GitHub Actions. When a version tag (e.g., `v0.1.0`) is pushed to the repository, the workflow cross-compiles binaries for all supported platforms and publishes them as a GitHub Release with auto-generated release notes.

To create a release:

```bash
git tag v0.1.0
git push origin v0.1.0
```

## Known Limitations

### Single Input Probing
`ffeta` probes the first `-i` input it encounters to determine total media duration. When working with multiple inputs of different lengths (e.g., `-i audio.wav -i video.mp4`), the probed duration may not reflect the actual output duration, causing inaccurate progress reporting.

### EMA Speed Ceiling
The EMA smoother applies a hardcoded maximum clip of `20.0x` to filter out instantaneous speed spikes from FFmpeg. On hardware capable of sustained encoding speeds above `20x`, the EMA will cap the reported speed and inflate the estimated time remaining.

### Unconditional Internal Flags
`ffeta` prepends `-hide_banner`, `-nostats`, and `-progress pipe:1` to all FFmpeg invocations. A warning is issued if a conflicting `-progress` flag is detected, but other verbosity flags (e.g., `-stats`) are not intercepted and may produce duplicated or cluttered output.

### Partial Processing
`ffeta` is designed for full-file transcoding and muxing jobs. Timeline-altering flags such as `-ss`, `-t`, or `-to` are not factored into the progress calculation, resulting in inaccurate ETA when trimming or slicing media. Support for these flags is planned.

## Roadmap

- [ ] **Partial Timeline Processing**
  Parse timeline flags (`-ss`, `-t`, `-to`) to adjust the expected duration and provide accurate ETA for trimmed or sliced media.
- [ ] **Intelligent Input Probing**
  Identify which input dictates the primary output length rather than defaulting to the first `-i` argument.
- [ ] **Smart Flag Passing**
  Remove the forced injection of `-hide_banner` and `-nostats`, allowing `ffeta` to respect user-specified verbosity.
- [ ] **Dynamic EMA Speed Ceiling**
  Allow the maximum speed clamp to be configured via flag or environment variable for high-throughput hardware.

## License

This project is licensed under the MIT License. See the [LICENSE](LICENSE) file for details.
