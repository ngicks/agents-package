package stdlogger

import (
	"bytes"
	"encoding/json"
	"flag"
	"io"
	"log/slog"
	"strings"
	"testing"
)

func TestRegisterFlags(t *testing.T) {
	newFlagSet := func() *flag.FlagSet {
		fs := flag.NewFlagSet("x", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		return fs
	}

	t.Run("defaults seed the config and the help text", func(t *testing.T) {
		fs := newFlagSet()
		c := RegisterFlags(fs, FormatText, slog.LevelInfo)
		if c.Format != FormatText || c.Level != slog.LevelInfo {
			t.Fatalf("Config = %+v, want text/info", *c)
		}
		var buf bytes.Buffer
		fs.SetOutput(&buf)
		fs.PrintDefaults()
		for _, want := range []string{"-log-format format", "(default text)", "-log-level level", "(default info)"} {
			if !strings.Contains(buf.String(), want) {
				t.Errorf("usage lacks %q:\n%s", want, buf.String())
			}
		}
	})

	t.Run("flags override defaults case-insensitively", func(t *testing.T) {
		fs := newFlagSet()
		c := RegisterFlags(fs, FormatText, slog.LevelInfo)
		if err := fs.Parse([]string{"-log-format", "JSON", "-log-level=Debug"}); err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if c.Format != FormatJSON || c.Level != slog.LevelDebug {
			t.Fatalf("Config = %+v, want json/debug", *c)
		}
	})

	t.Run("invalid values fail parsing", func(t *testing.T) {
		for _, args := range [][]string{
			{"-log-format", "xml"},
			{"-log-level", "loud"},
		} {
			fs := newFlagSet()
			RegisterFlags(fs, FormatText, slog.LevelInfo)
			if err := fs.Parse(args); err == nil {
				t.Errorf("Parse(%q) = nil, want error", args)
			}
		}
	})
}

func TestReadEnv(t *testing.T) {
	t.Run("hyphenated app name maps to underscored prefix", func(t *testing.T) {
		c := &Config{Format: FormatJSON, Level: slog.LevelInfo}
		err := ReadEnv(c, "my-tool", []string{
			"MY_TOOL_LOG_FORMAT=text",
			"MY_TOOL_LOG_LEVEL=debug",
		})
		if err != nil {
			t.Fatalf("ReadEnv: %v", err)
		}
		if c.Format != FormatText || c.Level != slog.LevelDebug {
			t.Fatalf("Config = %+v, want text/debug", *c)
		}
	})

	t.Run("missing and empty vars leave config untouched", func(t *testing.T) {
		c := &Config{Format: FormatJSON, Level: slog.LevelWarn}
		if err := ReadEnv(c, "mytool", []string{"OTHER=1", "MYTOOL_LOG_FORMAT="}); err != nil {
			t.Fatalf("ReadEnv: %v", err)
		}
		if c.Format != FormatJSON || c.Level != slog.LevelWarn {
			t.Fatalf("Config = %+v, want json/warn", *c)
		}
	})

	t.Run("case-insensitive values", func(t *testing.T) {
		c := &Config{Format: FormatJSON, Level: slog.LevelInfo}
		err := ReadEnv(c, "mytool", []string{"MYTOOL_LOG_FORMAT=TEXT", "MYTOOL_LOG_LEVEL=Fatal"})
		if err != nil {
			t.Fatalf("ReadEnv: %v", err)
		}
		if c.Format != FormatText || c.Level != LevelFatal {
			t.Fatalf("Config = %+v, want text/fatal", *c)
		}
	})

	t.Run("invalid value is reported and valid value still applies", func(t *testing.T) {
		c := &Config{Format: FormatText, Level: slog.LevelInfo}
		err := ReadEnv(c, "mytool", []string{"MYTOOL_LOG_FORMAT=xml", "MYTOOL_LOG_LEVEL=debug"})
		if err == nil || !strings.Contains(err.Error(), "MYTOOL_LOG_FORMAT") {
			t.Fatalf("ReadEnv error = %v, want one naming MYTOOL_LOG_FORMAT", err)
		}
		if c.Format != FormatText || c.Level != slog.LevelDebug {
			t.Fatalf("Config = %+v, want text/debug", *c)
		}
	})

	t.Run("both invalid values are reported", func(t *testing.T) {
		c := &Config{Format: FormatText, Level: slog.LevelInfo}
		err := ReadEnv(c, "mytool", []string{"MYTOOL_LOG_FORMAT=xml", "MYTOOL_LOG_LEVEL=loud"})
		if err == nil ||
			!strings.Contains(err.Error(), "MYTOOL_LOG_FORMAT") ||
			!strings.Contains(err.Error(), "MYTOOL_LOG_LEVEL") {
			t.Fatalf("ReadEnv error = %v, want both variables named", err)
		}
	})
}

func TestParseLevel(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want slog.Level
	}{
		{"trace", LevelTrace},
		{"debug", slog.LevelDebug},
		{"info", slog.LevelInfo},
		{"warn", slog.LevelWarn},
		{"error", slog.LevelError},
		{"fatal", LevelFatal},
	} {
		got, err := parseLevel(tc.in)
		if err != nil || got != tc.want {
			t.Errorf("parseLevel(%q) = %v, %v; want %v", tc.in, got, err, tc.want)
		}
		if name := levelName(tc.want); name != tc.in {
			t.Errorf("levelName(%v) = %q, want %q", tc.want, name, tc.in)
		}
	}
}

func TestBuildLoggerTo(t *testing.T) {
	t.Run("json format emits JSON with source", func(t *testing.T) {
		var buf bytes.Buffer
		BuildLoggerTo(&Config{Format: FormatJSON, Level: slog.LevelInfo}, &buf).Info("hello")
		var rec map[string]any
		if err := json.Unmarshal(buf.Bytes(), &rec); err != nil {
			t.Fatalf("output is not JSON: %v: %q", err, buf.String())
		}
		if rec["msg"] != "hello" || rec["source"] == nil {
			t.Fatalf("record = %v, want msg and source", rec)
		}
	})

	t.Run("text format emits text", func(t *testing.T) {
		var buf bytes.Buffer
		BuildLoggerTo(&Config{Format: FormatText, Level: slog.LevelInfo}, &buf).Info("hello")
		if !strings.Contains(buf.String(), "msg=hello") {
			t.Fatalf("output = %q, want text record", buf.String())
		}
	})

	t.Run("level filters records", func(t *testing.T) {
		var buf bytes.Buffer
		l := BuildLoggerTo(&Config{Format: FormatText, Level: slog.LevelWarn}, &buf)
		l.Info("dropped")
		if buf.Len() != 0 {
			t.Fatalf("info record written at warn level: %q", buf.String())
		}
		l.Log(t.Context(), LevelFatal, "kept")
		if !strings.Contains(buf.String(), "kept") {
			t.Fatalf("fatal record missing: %q", buf.String())
		}
	})
}
