package versioninfo

import (
	"strings"
	"testing"
)

func TestReadVersionInfo(t *testing.T) {
	info := ReadVersionInfo("v1.2.3-test")

	if info.Version != "v1.2.3-test" {
		t.Errorf("Version = %q, want %q", info.Version, "v1.2.3-test")
	}

	if info.GoVersion == "" {
		t.Error("GoVersion is empty")
	}

	if info.BuildFlags == nil {
		t.Error("BuildFlags is nil, want a non-nil slice")
	}

	for _, f := range info.BuildFlags {
		if strings.HasPrefix(f.Key, "vcs") {
			t.Errorf("BuildFlags holds %q", f.Key)
		}
	}
}

func TestInfo_write(t *testing.T) {
	cases := []struct {
		name     string
		info     Info
		wantText string
		wantJSON string
	}{
		{
			name: "full",
			info: Info{
				Version:    "v0.1.0",
				Commit:     "0123456789abcdef0123456789abcdef01234567",
				CommitTime: "2026-12-01T10:00:00Z",
				Modified:   true,
				GoVersion:  "go1.26.0",
				BuildFlags: []BuildFlag{
					{Key: "-ldflags", Value: "-s -w -X a=<b>&c"},
					{Key: "CGO_ENABLED", Value: "1"},
				},
			},
			wantText: `version:     v0.1.0
commit:      0123456789abcdef0123456789abcdef01234567 (modified)
commit time: 2026-12-01T10:00:00Z
go version:  go1.26.0
build flags:
  -ldflags=-s -w -X a=<b>&c
  CGO_ENABLED=1
`,
			wantJSON: `{
  "version": "v0.1.0",
  "commit": "0123456789abcdef0123456789abcdef01234567",
  "commit_time": "2026-12-01T10:00:00Z",
  "modified": true,
  "go_version": "go1.26.0",
  "build_flags": [
    {
      "key": "-ldflags",
      "value": "-s -w -X a=<b>&c"
    },
    {
      "key": "CGO_ENABLED",
      "value": "1"
    }
  ]
}
`,
		},
		{
			name: "no vcs info",
			info: Info{
				Version:    "v0.1.1-devel",
				GoVersion:  "go1.26.0",
				BuildFlags: []BuildFlag{{Key: "CGO_ENABLED", Value: "0"}},
			},
			wantText: `version:     v0.1.1-devel
go version:  go1.26.0
build flags:
  CGO_ENABLED=0
`,
			wantJSON: `{
  "version": "v0.1.1-devel",
  "commit": "",
  "commit_time": "",
  "modified": false,
  "go_version": "go1.26.0",
  "build_flags": [
    {
      "key": "CGO_ENABLED",
      "value": "0"
    }
  ]
}
`,
		},
		{
			name: "no build flags",
			info: Info{
				Version:    "v0.1.0",
				Commit:     "0123456789abcdef0123456789abcdef01234567",
				CommitTime: "2026-12-01T10:00:00Z",
				GoVersion:  "go1.26.0",
				BuildFlags: []BuildFlag{},
			},
			wantText: `version:     v0.1.0
commit:      0123456789abcdef0123456789abcdef01234567
commit time: 2026-12-01T10:00:00Z
go version:  go1.26.0
build flags:
`,
			wantJSON: `{
  "version": "v0.1.0",
  "commit": "0123456789abcdef0123456789abcdef01234567",
  "commit_time": "2026-12-01T10:00:00Z",
  "modified": false,
  "go_version": "go1.26.0",
  "build_flags": []
}
`,
		},
		{
			name: "nil build flags",
			info: Info{Version: "v0.1.0"},
			wantText: `version:     v0.1.0
build flags:
`,
			wantJSON: `{
  "version": "v0.1.0",
  "commit": "",
  "commit_time": "",
  "modified": false,
  "go_version": "",
  "build_flags": []
}
`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var text strings.Builder
			if err := tc.info.WriteText(&text); err != nil {
				t.Fatalf("WriteText: %v", err)
			}

			if got := text.String(); got != tc.wantText {
				t.Errorf("WriteText:\ngot:\n%s\nwant:\n%s", got, tc.wantText)
			}

			var js strings.Builder
			if err := tc.info.WriteJSON(&js); err != nil {
				t.Fatalf("WriteJSON: %v", err)
			}

			if got := js.String(); got != tc.wantJSON {
				t.Errorf("WriteJSON:\ngot:\n%s\nwant:\n%s", got, tc.wantJSON)
			}
		})
	}
}
