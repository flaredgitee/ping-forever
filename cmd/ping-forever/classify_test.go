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
	"strings"
	"testing"
)

func TestClassify(t *testing.T) {
	tests := []struct {
		name       string
		exitCode   int
		output     string
		wantKind   ResultKind
		wantRTT    float64
		wantHasRTT bool
		wantMsg    string
	}{
		{
			name:       "exit 0 with rtt",
			exitCode:   0,
			output:     "64 bytes from example.com: icmp_seq=1 ttl=56 time=12.3 ms\n",
			wantKind:   Success,
			wantRTT:    12.3,
			wantHasRTT: true,
		},
		{
			name:       "exit 0 with compact rtt form",
			exitCode:   0,
			output:     "64 bytes from example.com: time=12ms\n",
			wantKind:   Success,
			wantRTT:    12,
			wantHasRTT: true,
		},
		{
			name:     "exit 0 without rtt figure",
			exitCode: 0,
			output:   "reply received\n",
			wantKind: Success,
		},
		{
			name:     "exit 1 means no reply regardless of locale",
			exitCode: 1,
			output:   "\u8d85\u65f6\uff08timeout\uff09\n100% \u4e22\u5305\n",
			wantKind: Timeout,
			wantMsg:  "\u8d85\u65f6\uff08timeout\uff09\n100% \u4e22\u5305",
		},
		{
			name:     "exit 2 means error even with english loss text",
			exitCode: 2,
			output:   "ping: Destination host unreachable\n",
			wantKind: Error,
			wantMsg:  "ping: Destination host unreachable",
		},
		{
			name:     "unusual code with english loss text falls back to output",
			exitCode: 9,
			output:   "100% packet loss\n",
			wantKind: Timeout,
			wantMsg:  "100% packet loss",
		},
		{
			name:     "unusual code without markers is error",
			exitCode: 9,
			output:   "something odd\n",
			wantKind: Error,
			wantMsg:  "something odd",
		},
		{
			name:     "timeout message trimmed to five lines",
			exitCode: 1,
			output:   strings.Repeat("line\n", 10),
			wantKind: Timeout,
			wantMsg:  strings.TrimSuffix(strings.Repeat("line\n", 5), "\n"),
		},
		{
			name:     "error message trimmed to eight lines",
			exitCode: 2,
			output:   strings.Repeat("line\n", 10),
			wantKind: Error,
			wantMsg:  strings.TrimSuffix(strings.Repeat("line\n", 8), "\n"),
		},
		{
			name:     "windows carriage returns stripped",
			exitCode: 1,
			output:   "Request timed out.\r\n",
			wantKind: Timeout,
			wantMsg:  "Request timed out.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Classify(tt.exitCode, tt.output)
			if got.Kind != tt.wantKind {
				t.Fatalf("Classify(kind) = %v, want %v", got.Kind, tt.wantKind)
			}
			if tt.wantKind == Success && got.HasRTT != tt.wantHasRTT {
				t.Fatalf("Classify(HasRTT) = %v, want %v", got.HasRTT, tt.wantHasRTT)
			}
			if tt.wantKind == Success && tt.wantHasRTT && got.RTTMs != tt.wantRTT {
				t.Fatalf("Classify(RTTMs) = %v, want %v", got.RTTMs, tt.wantRTT)
			}
			if tt.wantKind != Success && got.Message != tt.wantMsg {
				t.Fatalf("Classify(Message) = %q, want %q", got.Message, tt.wantMsg)
			}
		})
	}
}

func TestExtractRTTFlexible(t *testing.T) {
	tests := map[string]struct {
		rtt float64
		ok  bool
	}{
		"time=12.3 ms":             {12.3, true},
		"time=12ms":                {12, true},
		"TIME=1.5 MS":              {1.5, true},
		"时间=0.043 毫秒":              {0.043, true},
		"0% packet loss, time 0ms": {0, false}, // summary line must not match
		"rtt min/avg/max = 0.5 ms": {0, false}, // summary line must not match
		"no figure here":           {0, false},
	}
	for output, want := range tests {
		rtt, ok := ExtractRTT(output)
		if ok != want.ok || (ok && rtt != want.rtt) {
			t.Fatalf("ExtractRTT(%q) = (%v, %v), want (%v, %v)", output, rtt, ok, want.rtt, want.ok)
		}
	}
}

func TestHookContextJSON(t *testing.T) {
	ctx, err := marshalHookContext("2026-12-12T08:15:30.123456789Z", "example.com",
		"timeout", "line1\nline2\n\"quoted\"")
	if err != nil {
		t.Fatalf("marshalHookContext error: %v", err)
	}
	// The multi-line, quote-bearing details must produce valid JSON
	// (this is the malformed-hook-JSON fix), with the original field order.
	want := `{"timestamp":"2026-12-12T08:15:30.123456789Z","target":"example.com",` +
		`"reason":"timeout","details":"line1\nline2\n\"quoted\""}`
	if string(ctx) != want {
		t.Fatalf("hook context JSON:\n got %s\nwant %s", ctx, want)
	}
}
