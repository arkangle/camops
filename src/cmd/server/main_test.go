package main

import (
	"log/slog"
	"testing"

	"camera-control/internal/camera"
)

func TestParseLogLevel(t *testing.T) {
	for _, tt := range []struct {
		in   string
		want slog.Level
	}{
		{"", slog.LevelInfo},
		{"INFO", slog.LevelInfo},
		{"debug", slog.LevelDebug},
		{" trace ", camera.LevelTrace},
	} {
		got, err := parseLogLevel(tt.in)
		if err != nil || got != tt.want {
			t.Errorf("parseLogLevel(%q) = %v, %v; want %v", tt.in, got, err, tt.want)
		}
	}
	if _, err := parseLogLevel("bogus"); err == nil {
		t.Error("parseLogLevel(\"bogus\") succeeded; want error")
	}
}
