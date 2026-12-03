package config

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"
	"time"
)

// goldenDuration 是 golden.json 中记录的一条 Node 时长解析结果。
type goldenDuration struct {
	Input   string  `json:"input"`
	Seconds *int64  `json:"seconds"`
	Error   *string `json:"error"`
}

func TestParseDurationMatchesGolden(t *testing.T) {
	data, err := os.ReadFile("../../testdata/golden.json")
	if err != nil {
		t.Fatalf("read golden.json: %v", err)
	}
	var golden struct {
		Durations []goldenDuration `json:"durations"`
	}
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatalf("decode golden.json: %v", err)
	}
	if len(golden.Durations) == 0 {
		t.Fatal("golden.json has no durations")
	}
	for _, tc := range golden.Durations {
		t.Run(tc.Input, func(t *testing.T) {
			if (tc.Seconds == nil) == (tc.Error == nil) {
				t.Fatalf("golden entry %q must have exactly one of seconds and error", tc.Input)
			}
			d, err := ParseDuration(tc.Input)
			if tc.Error != nil {
				if err == nil {
					t.Fatalf("ParseDuration(%q) = %v, want error", tc.Input, d)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseDuration(%q) error: %v", tc.Input, err)
			}
			if got := TokenLifetimeSeconds(d); got != *tc.Seconds {
				t.Fatalf("TokenLifetimeSeconds(ParseDuration(%q)) = %d, want %d", tc.Input, got, *tc.Seconds)
			}
		})
	}
}

func TestParseDurationUnits(t *testing.T) {
	tests := []struct {
		input string
		want  time.Duration
	}{
		{"1800", 1800 * time.Millisecond},
		{"250ms", 250 * time.Millisecond},
		{"2msec", 2 * time.Millisecond},
		{"2msecs", 2 * time.Millisecond},
		{"3millisecond", 3 * time.Millisecond},
		{"3milliseconds", 3 * time.Millisecond},
		{"45s", 45 * time.Second},
		{"45sec", 45 * time.Second},
		{"45secs", 45 * time.Second},
		{"1second", time.Second},
		{"45seconds", 45 * time.Second},
		{"30m", 30 * time.Minute},
		{"30min", 30 * time.Minute},
		{"30mins", 30 * time.Minute},
		{"1minute", time.Minute},
		{"30minutes", 30 * time.Minute},
		{"2h", 2 * time.Hour},
		{"2hr", 2 * time.Hour},
		{"2hrs", 2 * time.Hour},
		{"1hour", time.Hour},
		{"2hours", 2 * time.Hour},
		{"7d", 7 * 24 * time.Hour},
		{"1day", 24 * time.Hour},
		{"7days", 7 * 24 * time.Hour},
		{"2w", 14 * 24 * time.Hour},
		{"1week", 7 * 24 * time.Hour},
		{"2weeks", 14 * 24 * time.Hour},
		{"1y", 8766 * time.Hour},
		{"1yr", 8766 * time.Hour},
		{"2yrs", 2 * 8766 * time.Hour},
		{"1year", 8766 * time.Hour},
		{"2years", 2 * 8766 * time.Hour},
		{"1.5h", 90 * time.Minute},
		{".5h", 30 * time.Minute},
		{"-1h", -time.Hour},
		{"-.5s", -500 * time.Millisecond},
		{"10   MINUTES", 10 * time.Minute},
		{"1Ms", time.Millisecond},
		{"1.5", 1500 * time.Microsecond},
		{"0", 0},
	}
	for _, tc := range tests {
		t.Run(tc.input, func(t *testing.T) {
			got, err := ParseDuration(tc.input)
			if err != nil {
				t.Fatalf("ParseDuration(%q) error: %v", tc.input, err)
			}
			if got != tc.want {
				t.Fatalf("ParseDuration(%q) = %v, want %v", tc.input, got, tc.want)
			}
		})
	}
}

func TestParseDurationRejectsInvalid(t *testing.T) {
	tests := []string{
		"",
		"abc",
		"h",
		"1.",
		"1.5.5",
		"--1h",
		"+1h",
		"1h ",
		" 1h",
		"1\th",
		"1m30s",
		"1 0s",
		"10x",
		"1hours2",
		"1ſ",
		"1e3",
		"0x10",
		"1_000",
		"１s",
		strings.Repeat("1", 101),
		strings.Repeat("9", 98) + "zz",
	}
	for _, input := range tests {
		t.Run(input, func(t *testing.T) {
			if got, err := ParseDuration(input); err == nil {
				t.Fatalf("ParseDuration(%q) = %v, want error", input, got)
			}
		})
	}
}

func TestParseDurationSaturates(t *testing.T) {
	tests := []struct {
		input string
		want  time.Duration
	}{
		{"1000y", math.MaxInt64},
		{"293y", math.MaxInt64},
		{strings.Repeat("9", 30) + "d", math.MaxInt64},
		{strings.Repeat("9", 98) + "y", math.MaxInt64},
		{"-1000y", math.MinInt64},
		{"-" + strings.Repeat("9", 30) + "d", math.MinInt64},
	}
	for _, tc := range tests {
		t.Run(tc.input, func(t *testing.T) {
			got, err := ParseDuration(tc.input)
			if err != nil {
				t.Fatalf("ParseDuration(%q) error: %v", tc.input, err)
			}
			if got != tc.want {
				t.Fatalf("ParseDuration(%q) = %d, want %d", tc.input, got, tc.want)
			}
		})
	}
	if got := TokenLifetimeSeconds(math.MaxInt64); got != math.MaxInt64/int64(time.Second) {
		t.Fatalf("TokenLifetimeSeconds(max) = %d", got)
	}
	if got := TokenLifetimeSeconds(math.MinInt64); got != math.MinInt64/int64(time.Second)-1 {
		t.Fatalf("TokenLifetimeSeconds(min) = %d", got)
	}
}

func TestParseDurationAcceptsHundredCharacters(t *testing.T) {
	input := strings.Repeat("0", 99) + "1"
	got, err := ParseDuration(input)
	if err != nil {
		t.Fatalf("ParseDuration(100 characters) error: %v", err)
	}
	if got != time.Millisecond {
		t.Fatalf("ParseDuration(100 characters) = %v, want 1ms", got)
	}
}

func TestTokenLifetimeSeconds(t *testing.T) {
	tests := []struct {
		in   time.Duration
		want int64
	}{
		{0, 0},
		{999 * time.Millisecond, 0},
		{time.Second, 1},
		{1999 * time.Millisecond, 1},
		{1800 * time.Second, 1800},
		{-time.Nanosecond, -1},
		{-time.Second, -1},
		{-1500 * time.Millisecond, -2},
	}
	for _, tc := range tests {
		t.Run(tc.in.String(), func(t *testing.T) {
			if got := TokenLifetimeSeconds(tc.in); got != tc.want {
				t.Fatalf("TokenLifetimeSeconds(%v) = %d, want %d", tc.in, got, tc.want)
			}
		})
	}
}
