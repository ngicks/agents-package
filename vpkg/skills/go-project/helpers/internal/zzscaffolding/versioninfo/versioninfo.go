// Package versioninfo combines a project-supplied version string with the
// build info embedded by `go build` (via runtime/debug.ReadBuildInfo) and
// renders it as text or JSON.
//
// The project's version constant lives in
// internal/zzscaffolding/libver/libver.go. The module root package passes it
// to ReadVersionInfo.
package versioninfo

import (
	"encoding/json"
	"fmt"
	"io"
	"runtime/debug"
	"strings"
)

// Info is the combined version + build descriptor returned by ReadVersionInfo.
// The JSON keys are stable; scripts may rely on them.
//
// VCS-derived fields are empty when build info lacks them (e.g. tests,
// `-buildvcs=false`, or builds outside a VCS checkout).
type Info struct {
	Version    string `json:"version"`     // the project-supplied version string
	Commit     string `json:"commit"`      // vcs.revision
	CommitTime string `json:"commit_time"` // vcs.time
	Modified   bool   `json:"modified"`    // vcs.modified == "true"
	GoVersion  string `json:"go_version"`  // the toolchain that built the binary
	// BuildFlags are the build settings other than the vcs ones, in the
	// order the build info lists them: the flags of go build, such as
	// -ldflags and -tags, and the environment that affects the build, such
	// as CGO_ENABLED and GOOS.
	BuildFlags []BuildFlag `json:"build_flags"`
}

// BuildFlag is one build setting.
//
// It replaces debug.BuildSetting, which has no JSON tags and would marshal
// as "Key" / "Value".
type BuildFlag struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// ReadVersionInfo combines version with the build info recorded by
// `go build`. Pass the project's Version constant; the rest is derived
// from runtime/debug.ReadBuildInfo.
func ReadVersionInfo(version string) Info {
	info := Info{Version: version, BuildFlags: []BuildFlag{}}

	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return info
	}

	info.GoVersion = bi.GoVersion
	for _, s := range bi.Settings {
		switch {
		case s.Key == "vcs.revision":
			info.Commit = s.Value
		case s.Key == "vcs.time":
			info.CommitTime = s.Value
		case s.Key == "vcs.modified":
			info.Modified = s.Value == "true"
		case !strings.HasPrefix(s.Key, "vcs"):
			info.BuildFlags = append(info.BuildFlags, BuildFlag{Key: s.Key, Value: s.Value})
		}
	}

	return info
}

// WriteText writes i to w, one field each line and one build flag each line.
// It leaves out the empty fields, except the "build flags:" header.
func (i Info) WriteText(w io.Writer) error {
	var b strings.Builder

	fmt.Fprintf(&b, "version:     %s\n", i.Version)

	if i.Commit != "" {
		modified := ""
		if i.Modified {
			modified = " (modified)"
		}

		fmt.Fprintf(&b, "commit:      %s%s\n", i.Commit, modified)
	}

	if i.CommitTime != "" {
		fmt.Fprintf(&b, "commit time: %s\n", i.CommitTime)
	}

	if i.GoVersion != "" {
		fmt.Fprintf(&b, "go version:  %s\n", i.GoVersion)
	}

	b.WriteString("build flags:\n")

	for _, f := range i.BuildFlags {
		fmt.Fprintf(&b, "  %s=%s\n", f.Key, f.Value)
	}

	_, err := io.WriteString(w, b.String())

	return err
}

// WriteJSON writes i to w as indented JSON followed by a newline.
func (i Info) WriteJSON(w io.Writer) error {
	// An Info built by hand may hold a nil BuildFlags; consumers expect an
	// array, never null.
	if i.BuildFlags == nil {
		i.BuildFlags = []BuildFlag{}
	}

	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	// Build flags such as -ldflags may contain <, > or &; keep them readable.
	enc.SetEscapeHTML(false)

	return enc.Encode(i)
}
