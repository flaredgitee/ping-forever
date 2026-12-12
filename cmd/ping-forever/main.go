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

// Command ping-forever pings a target once per cycle, forever, and runs
// a hook command on every failed cycle (level-triggered) so a repair
// step can retry until the target answers again.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func main() {
	cfg, err := ParseArgs(os.Args[1:])
	if err != nil {
		fmt.Println("Error parsing args:", err)
		os.Exit(2)
	}

	loopInterval := 1 // seconds; default when -i is not given
	if cfg.HasInterval {
		loopInterval = cfg.IntervalSeconds
	}

	fmt.Printf("Starting ping-forever for target=%s\n", cfg.Target)

	sigCtx, stopSignals := signal.NotifyContext(context.Background(),
		os.Interrupt, syscall.SIGTERM)
	defer stopSignals()

	isWindows := runtime.GOOS == "windows"
	down := false          // last observed state; RECOVERED prints on down -> up
	var lastHook time.Time // zero = never run

	for {
		result := RunPing(sigCtx, cfg, BuildPingCommand(cfg, isWindows))
		if sigCtx.Err() != nil {
			fmt.Println("Interrupted, exiting")
			return
		}

		switch result.Kind {
		case Success:
			line := "OK"
			if down {
				line = "RECOVERED"
				down = false
			}
			fmt.Println(successLine(line, cfg.Target, result))
		case Timeout:
			down = true
			fmt.Println("TIMEOUT -", result.Message)
			maybeHook(cfg, result, "timeout", &lastHook)
		case Error:
			down = true
			fmt.Println("ERROR -", result.Message)
			maybeHook(cfg, result, "error", &lastHook)
		}

		select {
		case <-time.After(time.Duration(loopInterval) * time.Second):
		case <-sigCtx.Done():
			fmt.Println("Interrupted, exiting")
			return
		}
	}
}

// successLine renders the per-cycle success line ("OK"/"RECOVERED").
func successLine(kind, target string, r PingResult) string {
	if !r.HasRTT {
		return fmt.Sprintf("%s - %s", kind, target)
	}
	return fmt.Sprintf("%s - %s rtt=%sms", kind, target,
		strconv.FormatFloat(r.RTTMs, 'f', -1, 64))
}

// maybeHook runs the hook for a failed cycle when pacing allows it.
// Hook runs are NOT cancelled by process signals: a shutdown waits for
// the in-flight run (its own 60 s watchdog bounds it).
func maybeHook(cfg Config, result PingResult, reason string, lastHook *time.Time) {
	if len(cfg.Hook) == 0 {
		return
	}
	if cfg.HookPaceSeconds > 0 &&
		time.Since(*lastHook) < time.Duration(cfg.HookPaceSeconds)*time.Second {
		return
	}
	*lastHook = time.Now()

	ctx, err := marshalHookContext(
		time.Now().UTC().Format(time.RFC3339Nano),
		cfg.Target, reason, result.Message,
	)
	if err != nil {
		fmt.Println("Hook execution error:", err)
		return
	}

	out, err := RunHook(cfg.Hook, ctx)
	if err != nil {
		fmt.Println("Hook execution error:", err)
		return
	}
	if out.ExitCode == 0 {
		fmt.Println("Hook executed successfully (exit=0)")
	} else {
		fmt.Printf("Hook exited with code=%d\n", out.ExitCode)
	}
	if strings.TrimSpace(out.Stdout) != "" {
		fmt.Println("Hook stdout:", out.Stdout)
	}
	if strings.TrimSpace(out.Stderr) != "" {
		fmt.Println("Hook stderr:", out.Stderr)
	}
}

// usage prints a self-describing flag summary (also shown by -h).
func usage(fs *flag.FlagSet) {
	fmt.Fprintf(fs.Output(), `Usage: ping-forever [flags] <target>

Pings <target> once per cycle, forever, printing one line per cycle.
On every failed cycle it runs the -H hook command (level-triggered,
so a repair hook retries until pings recover).

Flags:
`)
	fs.PrintDefaults()
}
