package logging

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNew_DefaultLevel(t *testing.T) {
	l := New("info", "text")
	require.NotNil(t, l)
}

func TestNew_JSONFormat(t *testing.T) {
	l := New("debug", "json")
	require.NotNil(t, l)
}

func TestNew_TextFormat(t *testing.T) {
	l := New("warn", "text")
	require.NotNil(t, l)
}

func TestNew_ErrorLevel(t *testing.T) {
	l := New("error", "json")
	require.NotNil(t, l)
}

func TestNew_UnknownLevel(t *testing.T) {
	l := New("unknown", "text")
	require.NotNil(t, l)
}

func TestNew_WarningLevel(t *testing.T) {
	l := New("warning", "json")
	require.NotNil(t, l)
}

func TestParseLevel(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"debug", "DEBUG"},
		{"warn", "WARN"},
		{"warning", "WARN"},
		{"error", "ERROR"},
		{"info", "INFO"},
		{"INFO", "INFO"},
		{"", "INFO"},
		{"unknown", "INFO"},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := parseLevel(tt.input)
			require.Equal(t, tt.want, got.String())
		})
	}
}
