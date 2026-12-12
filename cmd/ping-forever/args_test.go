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
)

func TestParseArgs(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		want    Config
		wantErr bool
	}{
		{
			name: "full flag set with hook",
			args: []string{"-t", "15000", "-i", "5", "-H", "ping-repair", "example.com"},
			want: Config{
				Target:          "example.com",
				Hook:            []string{"ping-repair"},
				TimeoutMillis:   15000,
				HasTimeout:      true,
				IntervalSeconds: 5,
				HasInterval:     true,
				IPVersion:       IPUnspecified,
			},
		},
		{
			name: "defaults when flags absent",
			args: []string{"example.com"},
			want: Config{Target: "example.com", Hook: nil, IPVersion: IPUnspecified},
		},
		{
			name: "hook split drops empty parts",
			args: []string{"-H", "  a  b  ", "example.com"},
			want: Config{Target: "example.com", Hook: []string{"a", "b"}, IPVersion: IPUnspecified},
		},
		{
			name: "blank hook means no hook",
			args: []string{"-H", "   ", "example.com"},
			want: Config{Target: "example.com", IPVersion: IPUnspecified},
		},
		{
			name: "conflicting -4 -6 falls back to unspecified",
			args: []string{"-4", "-6", "example.com"},
			want: Config{Target: "example.com", IPVersion: IPUnspecified},
		},
		{
			name: "ipv4 and ipv6 flags",
			args: []string{"-4", "example.com"},
			want: Config{Target: "example.com", IPVersion: IPV4},
		},
		{
			name: "interval zero is explicit",
			args: []string{"-i", "0", "example.com"},
			want: Config{Target: "example.com", IntervalSeconds: 0, HasInterval: true, IPVersion: IPUnspecified},
		},
		{
			name: "negative interval means unspecified",
			args: []string{"-i", "-5", "example.com"},
			want: Config{Target: "example.com", IPVersion: IPUnspecified},
		},
		{
			name: "hook pace flag",
			args: []string{"-R", "60", "example.com"},
			want: Config{Target: "example.com", HookPaceSeconds: 60, IPVersion: IPUnspecified},
		},
		{
			name:    "invalid timeout value",
			args:    []string{"-t", "abc", "example.com"},
			wantErr: true,
		},
		{
			name:    "fractional timeout rejected",
			args:    []string{"-t", "12.5", "example.com"},
			wantErr: true,
		},
		{
			name:    "missing target",
			args:    []string{"-t", "500"},
			wantErr: true,
		},
		{
			name:    "extra positional",
			args:    []string{"example.com", "other.example.com"},
			wantErr: true,
		},
		{
			name:    "unknown flag",
			args:    []string{"-x", "example.com"},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseArgs(tt.args)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ParseArgs(%q) = %+v, want error", tt.args, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseArgs(%q) unexpected error: %v", tt.args, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("ParseArgs(%q):\n got %+v\nwant %+v", tt.args, got, tt.want)
			}
		})
	}
}
