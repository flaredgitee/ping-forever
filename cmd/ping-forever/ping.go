// Copyright 2025 flaredgitee
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ResultKind classifies one ping cycle.
type ResultKind int

const (
	Success ResultKind = iota
	Timeout
	Error
)

// Config is the parsed command line.
type Config struct {
	Target          string
	Hook            []string // space-split -H value (empty parts dropped)
	TimeoutMillis   int64    // -t; meaningful only when HasTimeout
	HasTimeout      bool
	IntervalSeconds int // -i; meaningful only when HasInterval
	HasInterval     bool
	IPVersion       IPVersion
	HookPaceSeconds int64 // -R; 0 = run the hook on every failed cycle
}

// IPVersion is the address-family selector (-4 / -6). A conflict
// between the two falls back to unspecified, matching the original.
type IPVersion int

const (
	IPUnspecified IPVersion = iota
	IPV4
	IPV6
)

// ParseArgs parses the command line into a Config. It mirrors the
// original flag surface: -t milliseconds, -i seconds, -H hook command,
// -4/-6 family, -R hook re-fire floor, plus exactly one target.
func ParseArgs(args []string) (Config, error) {
	fs := flag.NewFlagSet("ping-forever", flag.ContinueOnError)
	fs.Usage = func() { usage(fs) }

	var timeoutRaw, hookRaw string
	var interval int
	var hookPace int64
	var flag4, flag6 bool
	fs.StringVar(&timeoutRaw, "t", "", "ping timeout in milliseconds")
	fs.StringVar(&timeoutRaw, "timeout", "", "alias for -t")
	fs.IntVar(&interval, "i", -1, "interval seconds between pings")
	fs.IntVar(&interval, "interval", -1, "alias for -i")
	fs.StringVar(&hookRaw, "H", "", "hook command to run on failure")
	fs.StringVar(&hookRaw, "hook", "", "alias for -H")
	fs.Int64Var(&hookPace, "R", 0,
		"minimum seconds between hook runs while down (0 = every failed cycle)")
	fs.BoolVar(&flag4, "4", false, "force IPv4")
	fs.BoolVar(&flag6, "6", false, "force IPv6")

	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}
	if fs.NArg() != 1 {
		return Config{}, errors.New("exactly one target required")
	}

	var ipVersion IPVersion
	switch {
	case flag4 && flag6:
		ipVersion = IPUnspecified // conflicting, let the system decide
	case flag4:
		ipVersion = IPV4
	case flag6:
		ipVersion = IPV6
	}

	var hook []string
	if strings.TrimSpace(hookRaw) != "" {
		for _, part := range strings.Split(hookRaw, " ") {
			if part != "" {
				hook = append(hook, part)
			}
		}
	}

	cfg := Config{
		Target:          fs.Arg(0),
		Hook:            hook,
		IPVersion:       ipVersion,
		HookPaceSeconds: hookPace,
	}
	if strings.TrimSpace(timeoutRaw) != "" {
		t, err := strconv.ParseInt(timeoutRaw, 10, 64)
		if err != nil {
			return Config{}, fmt.Errorf("invalid timeout value: %s", timeoutRaw)
		}
		cfg.TimeoutMillis, cfg.HasTimeout = t, true
	}
	if interval >= 0 {
		cfg.IntervalSeconds, cfg.HasInterval = interval, true
	}
	return cfg, nil
}

// BuildPingCommand builds the ping argv for one cycle. The flag order
// matches the original exactly: family, deadline, interval, count.
// Unix expresses the deadline as whole seconds (ceiling); Windows takes
// milliseconds directly and has no per-invocation interval.
func BuildPingCommand(cfg Config, isWindows bool) []string {
	args := []string{"ping"}
	switch cfg.IPVersion {
	case IPV4:
		args = append(args, "-4")
	case IPV6:
		args = append(args, "-6")
	}
	if cfg.HasTimeout {
		if isWindows {
			args = append(args, "-w", strconv.FormatInt(cfg.TimeoutMillis, 10))
		} else {
			seconds := (cfg.TimeoutMillis + 999) / 1000 // ceiling
			args = append(args, "-W", strconv.FormatInt(seconds, 10))
		}
	}
	if cfg.HasInterval && !isWindows {
		args = append(args, "-i", strconv.Itoa(cfg.IntervalSeconds))
	}
	if isWindows {
		args = append(args, "-n", "1")
	} else {
		args = append(args, "-c", "1")
	}
	return append(args, cfg.Target)
}

// PingResult is the outcome of one ping run.
type PingResult struct {
	Kind    ResultKind
	RTTMs   float64 // valid only when HasRTT
	HasRTT  bool
	Message string // failure text ("ping process timed out" or trimmed output)
}

// Watchdog returns the in-tool kill deadline for one ping run. It is
// always at least ping's own deadline (ceil to seconds on Unix) plus a
// one-second grace, so the watchdog can only catch a hung ping, never
// preempt a legitimate wait. Without -t the original's 30 s default is
// kept.
func Watchdog(cfg Config, isWindows bool) time.Duration {
	if !cfg.HasTimeout {
		return 30 * time.Second
	}
	deadline := cfg.TimeoutMillis // Windows -w is already milliseconds
	if !isWindows {
		deadline = ((cfg.TimeoutMillis + 999) / 1000) * 1000
	}
	return time.Duration(deadline)*time.Millisecond + time.Second
}

// RunPing runs one ping under the watchdog. A ctx cancellation (process
// signal) kills the child and is reported by the caller via ctx.Err().
func RunPing(ctx context.Context, cfg Config, argv []string) PingResult {
	runCtx, cancel := context.WithTimeout(ctx, Watchdog(cfg, isWindowsGOOS()))
	defer cancel()

	cmd := exec.CommandContext(runCtx, argv[0], argv[1:]...)
	out := &syncBuffer{}
	cmd.Stdout = out
	cmd.Stderr = out // merged stream, matching the original

	if err := cmd.Start(); err != nil {
		return PingResult{Kind: Error, Message: err.Error()}
	}
	_ = cmd.Wait()

	if ctx.Err() != nil {
		return PingResult{Kind: Error, Message: "interrupted"}
	}
	if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
		return PingResult{Kind: Timeout, Message: "ping process timed out"}
	}
	if cmd.ProcessState == nil {
		return PingResult{Kind: Error, Message: "ping process failed to run"}
	}
	return Classify(cmd.ProcessState.ExitCode(), out.String())
}

// Classify maps a finished ping run to a result. Exit codes are the
// primary, locale-independent signal (0 = replied, 1 = no reply,
// 2 = other error); output text only breaks ties for unusual codes.
func Classify(exitCode int, output string) PingResult {
	switch exitCode {
	case 0:
		rtt, has := ExtractRTT(output)
		return PingResult{Kind: Success, RTTMs: rtt, HasRTT: has}
	case 1:
		return PingResult{Kind: Timeout, Message: trimLines(output, 5)}
	case 2:
		return PingResult{Kind: Error, Message: trimLines(output, 8)}
	}
	if isTimeoutOutput(output) {
		return PingResult{Kind: Timeout, Message: trimLines(output, 5)}
	}
	return PingResult{Kind: Error, Message: trimLines(output, 8)}
}

// rttPattern extracts the milliseconds figure from a ping reply line.
// The time= prefix is anchored so summary-line figures ("time 0ms")
// cannot produce a false rtt; the 时间=/毫秒 alternation covers zh_CN
// iputils output.
var rttPattern = regexp.MustCompile(`(?i)(?:time=|时间=)\s*([0-9]+(?:\.[0-9]+)?)\s*(?:ms|毫秒)`)

// ExtractRTT pulls the reply-line milliseconds figure from ping output.
func ExtractRTT(output string) (float64, bool) {
	m := rttPattern.FindStringSubmatch(output)
	if m == nil {
		return 0, false
	}
	rtt, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0, false
	}
	return rtt, true
}

// timeoutMarkers are the (case-insensitive) output phrases that mark a
// timeout when the exit code alone cannot.
var timeoutMarkers = []string{
	"timed out",
	"100% packet loss",
	"destination host unreachable",
}

func isTimeoutOutput(s string) bool {
	s = strings.ToLower(s)
	for _, marker := range timeoutMarkers {
		if strings.Contains(s, marker) {
			return true
		}
	}
	return false
}

// trimLines keeps at most n lines of output, mirroring the original's
// failure-message trimming (Kotlin lines(): no trailing empty element).
func trimLines(output string, n int) string {
	output = strings.TrimSuffix(output, "\n")
	lines := strings.Split(output, "\n")
	if len(lines) > n {
		lines = lines[:n]
	}
	for i, line := range lines {
		lines[i] = strings.TrimSuffix(line, "\r")
	}
	return strings.Join(lines, "\n")
}

// syncBuffer merges stdout+stderr writes from exec's reader goroutines.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
