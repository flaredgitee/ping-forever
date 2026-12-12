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
	"encoding/json"
	"errors"
	"os/exec"
	"runtime"
	"time"
)

// hookContext is the JSON document piped to the hook on stdin.
// Field order matches the original contract; encoding/json guarantees
// valid escaping for multi-line details.
type hookContext struct {
	Timestamp string `json:"timestamp"`
	Target    string `json:"target"`
	Reason    string `json:"reason"`
	Details   string `json:"details"`
}

// HookOutput is the captured result of one hook run.
type HookOutput struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

// marshalHookContext serializes the hook stdin document.
func marshalHookContext(timestamp, target, reason, details string) ([]byte, error) {
	return json.Marshal(hookContext{
		Timestamp: timestamp,
		Target:    target,
		Reason:    reason,
		Details:   details,
	})
}

// hookWatchdog bounds a hook run; on expiry the hook is killed.
const hookWatchdog = 60 * time.Second

// RunHook executes the hook argv once, piping context JSON to stdin
// and capturing stdout/stderr. A non-zero hook exit is reported in
// HookOutput, not as an error; the error return covers spawn failure
// and the watchdog.
func RunHook(hook []string, contextJSON []byte) (HookOutput, error) {
	runCtx, cancel := context.WithTimeout(context.Background(), hookWatchdog)
	defer cancel()

	cmd := exec.CommandContext(runCtx, hook[0], hook[1:]...)
	cmd.Stdin = bytes.NewReader(contextJSON)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Start(); err != nil {
		return HookOutput{}, err
	}
	if err := cmd.Wait(); err != nil {
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
			return HookOutput{}, errors.New("hook timed out")
		}
		// Fall through: a non-zero exit still carries its output.
	}
	if cmd.ProcessState == nil {
		return HookOutput{}, errors.New("hook process failed to run")
	}
	return HookOutput{
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
		ExitCode: cmd.ProcessState.ExitCode(),
	}, nil
}

// isWindowsGOOS reports whether the current host is Windows, matching
// the original's os.name check.
func isWindowsGOOS() bool {
	return runtime.GOOS == "windows"
}
