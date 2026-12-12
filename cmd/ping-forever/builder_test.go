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
	"reflect"
	"testing"
	"time"
)

func TestBuildPingCommand(t *testing.T) {
	tests := []struct {
		name      string
		cfg       Config
		isWindows bool
		want      []string
	}{
		{
			name: "unix full flag set keeps original order",
			cfg: Config{
				Target: "example.com", TimeoutMillis: 500, HasTimeout: true,
				IntervalSeconds: 5, HasInterval: true, IPVersion: IPV4,
			},
			want: []string{"ping", "-4", "-W", "1", "-i", "5", "-c", "1", "example.com"},
		},
		{
			name: "unix whole-second timeout passes through",
			cfg: Config{
				Target: "example.com", TimeoutMillis: 15000, HasTimeout: true,
				IntervalSeconds: 5, HasInterval: true,
			},
			want: []string{"ping", "-W", "15", "-i", "5", "-c", "1", "example.com"},
		},
		{
			name: "unix sub-second timeout rounds the deadline up",
			cfg:  Config{Target: "example.com", TimeoutMillis: 1500, HasTimeout: true},
			want: []string{"ping", "-W", "2", "-c", "1", "example.com"},
		},
		{
			name: "unix without -t and -i omits both",
			cfg:  Config{Target: "example.com"},
			want: []string{"ping", "-c", "1", "example.com"},
		},
		{
			name: "ipv6 flag",
			cfg:  Config{Target: "example.com", IPVersion: IPV6},
			want: []string{"ping", "-6", "-c", "1", "example.com"},
		},
		{
			name: "windows takes milliseconds directly",
			cfg: Config{
				Target: "example.com", TimeoutMillis: 500, HasTimeout: true,
				IntervalSeconds: 5, HasInterval: true,
			},
			isWindows: true,
			want:      []string{"ping", "-w", "500", "-n", "1", "example.com"},
		},
		{
			name:      "windows ignores the interval flag",
			cfg:       Config{Target: "example.com", IntervalSeconds: 5, HasInterval: true},
			isWindows: true,
			want:      []string{"ping", "-n", "1", "example.com"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := BuildPingCommand(tt.cfg, tt.isWindows)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("BuildPingCommand:\n got %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestWatchdog(t *testing.T) {
	tests := []struct {
		name      string
		cfg       Config
		isWindows bool
		want      time.Duration
	}{
		{
			name: "sub-second timeout: deadline ceil + grace",
			cfg:  Config{TimeoutMillis: 500, HasTimeout: true},
			want: 2 * time.Second, // 1 s ping deadline + 1 s grace
		},
		{
			name: "non-integral timeout never shorter than ping deadline",
			cfg:  Config{TimeoutMillis: 1500, HasTimeout: true},
			want: 3 * time.Second, // 2 s ping deadline + 1 s grace
		},
		{
			name: "deployed value 15000",
			cfg:  Config{TimeoutMillis: 15000, HasTimeout: true},
			want: 16 * time.Second,
		},
		{
			name:      "windows deadline is already milliseconds",
			cfg:       Config{TimeoutMillis: 500, HasTimeout: true},
			isWindows: true,
			want:      1500 * time.Millisecond,
		},
		{
			name: "no -t keeps the 30 s default",
			cfg:  Config{},
			want: 30 * time.Second,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Watchdog(tt.cfg, tt.isWindows)
			if got != tt.want {
				t.Fatalf("Watchdog = %v, want %v", got, tt.want)
			}
		})
	}
}
