// Package cobralogger builds the application's *slog.Logger from the
// persistent "--log-format" and "--log-level" flags of a Cobra command and
// from the <NAME>_LOG_FORMAT / <NAME>_LOG_LEVEL environment variables.
//
// Logging is always on. The caller supplies the application's default format
// and level; they apply when neither a flag nor an environment variable sets a
// value.
package cobralogger

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

const (
	LevelTrace = slog.Level(-8)
	LevelFatal = slog.Level(12)
)

const (
	FormatText = "text"
	FormatJSON = "json"
)

// Config is the logger configuration.
// Format is FormatText or FormatJSON.
type Config struct {
	Format string
	Level  slog.Level
}

// RegisterFlags registers "--log-format" and "--log-level" as persistent flags
// on cmd and returns the *Config they populate during flag parsing.
//
// defaultFormat and defaultLevel seed the Config and appear as the flags'
// default text in help output. Flag values are case-insensitive.
func RegisterFlags(cmd *cobra.Command, defaultFormat string, defaultLevel slog.Level) *Config {
	config := &Config{
		Format: defaultFormat,
		Level:  defaultLevel,
	}
	f := cmd.PersistentFlags()
	f.Var(
		(*formatValue)(&config.Format),
		"log-format",
		`log format: "text" or "json" (case-insensitive)`,
	)
	f.Var(
		(*levelValue)(&config.Level),
		"log-level",
		`log level: "trace", "debug", "info", "warn", "error", or "fatal" (case-insensitive)`,
	)
	return config
}

// ReadEnv overrides config from environment variables.
//
// env is a slice of "KEY=VALUE" entries (the form returned by os.Environ).
// The variable names derive from appName, upper-cased with hyphens turned
// into underscores ("my-tool" → "MY_TOOL"):
//
//   - <NAME>_LOG_FORMAT overrides Format. Accepts "text" or "json".
//   - <NAME>_LOG_LEVEL overrides Level. Accepts "trace", "debug", "info",
//     "warn", "error", or "fatal".
//
// Values are case-insensitive. An empty or missing variable leaves its field
// alone. ReadEnv applies every valid variable and returns the joined errors of
// the invalid ones, leaving their fields unchanged.
func ReadEnv(config *Config, appName string, env []string) error {
	prefix := strings.ReplaceAll(strings.ToUpper(appName), "-", "_")
	formatKey := prefix + "_LOG_FORMAT"
	levelKey := prefix + "_LOG_LEVEL"
	values := lookupEnv(env, formatKey, levelKey)

	var errs []error
	if v := values[formatKey]; v != "" {
		format, err := parseFormat(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", formatKey, err))
		} else {
			config.Format = format
		}
	}
	if v := values[levelKey]; v != "" {
		level, err := parseLevel(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", levelKey, err))
		} else {
			config.Level = level
		}
	}
	return errors.Join(errs...)
}

// BuildLogger constructs the slog.Logger described by config, writing to
// os.Stderr.
func BuildLogger(config *Config) *slog.Logger {
	return BuildLoggerTo(config, os.Stderr)
}

// BuildLoggerTo is BuildLogger with an explicit io.Writer destination.
func BuildLoggerTo(config *Config, w io.Writer) *slog.Logger {
	opts := &slog.HandlerOptions{
		AddSource: true,
		Level:     config.Level,
	}
	if config.Format == FormatJSON {
		return slog.New(slog.NewJSONHandler(w, opts))
	}
	return slog.New(slog.NewTextHandler(w, opts))
}

type formatValue string

func (v *formatValue) String() string { return string(*v) }
func (v *formatValue) Type() string   { return "format" }

func (v *formatValue) Set(s string) error {
	format, err := parseFormat(s)
	if err != nil {
		return err
	}
	*v = formatValue(format)
	return nil
}

type levelValue slog.Level

func (v *levelValue) String() string { return levelName(slog.Level(*v)) }
func (v *levelValue) Type() string   { return "level" }

func (v *levelValue) Set(s string) error {
	level, err := parseLevel(s)
	if err != nil {
		return err
	}
	*v = levelValue(level)
	return nil
}

func lookupEnv(env []string, keys ...string) map[string]string {
	out := make(map[string]string, len(keys))
	for _, e := range env {
		k, v, ok := strings.Cut(e, "=")
		if !ok {
			continue
		}
		for _, want := range keys {
			if k == want {
				out[k] = v
			}
		}
	}
	return out
}

func parseFormat(s string) (string, error) {
	switch v := strings.ToLower(s); v {
	case FormatText, FormatJSON:
		return v, nil
	}
	return "", fmt.Errorf(`must be "text" or "json" (case-insensitive), got %q`, s)
}

var levelNames = []struct {
	name  string
	level slog.Level
}{
	{"trace", LevelTrace},
	{"debug", slog.LevelDebug},
	{"info", slog.LevelInfo},
	{"warn", slog.LevelWarn},
	{"error", slog.LevelError},
	{"fatal", LevelFatal},
}

func parseLevel(s string) (slog.Level, error) {
	lower := strings.ToLower(s)
	for _, n := range levelNames {
		if n.name == lower {
			return n.level, nil
		}
	}
	return 0, fmt.Errorf(
		`must be one of "trace", "debug", "info", "warn", "error", "fatal" (case-insensitive), got %q`,
		s,
	)
}

// levelName falls back to slog's own spelling for a level outside the named
// set, so a caller-supplied default still renders in help output.
func levelName(level slog.Level) string {
	for _, n := range levelNames {
		if n.level == level {
			return n.name
		}
	}
	return level.String()
}
