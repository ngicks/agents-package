# Config rendering (`RenderConfig` and `templateutil`)

`RenderConfig` prints the resolved configuration as indented JSON, or renders a Go `text/template` against it.
Two files implement it:

- `{{NAME}}/cli/config.go`: `RenderConfig` and `TemplateFuncHelp`. Presentation lives here, so `./cmd` only loads the config and writes the output to stdout.
- `internal/templateutil/templateutil.go`: the shared template `FuncMap` (`json`, plus any project-specific helpers) and its single-source-of-truth help (`FuncDocs` / `FuncHelp`).

Callers:

- Cobra interface: the mandatory `config` subcommand ([template](cobra-command-templates.md#cmdnamecommandsconfiggo)) calls `RenderConfig` with its `--format` value.
- Std interface: an optional `-print-config` flag calls `RenderConfig(os.Stdout, cfg, "")`.

Why a shared `templateutil`: nearly every `--format` template wants at least `json` (to dump a sub-value as JSON), and keeping the func docs beside the func map means the command help can't drift from what the templates actually expose — `TemplateFuncHelp` reads straight from `FuncDocs`.

Multi-module: `{{NAME}}/cli/config.go` becomes `<name>cli/cli/config.go`, importing `<base>/<name>lib` for `Config`; `internal/templateutil` lives in the CLI module.

Read this file when writing the `config` subcommand, a `-print-config` flag, or another `--format` renderer.
The `Config` type it renders is defined in [configuration.md](configuration.md).

## Contents

- [`{{NAME}}/cli/config.go` (presentation)](#namecliconfiggo-presentation)
- [`internal/templateutil/templateutil.go` (shared template funcs)](#internaltemplateutiltemplateutilgo-shared-template-funcs)

## `{{NAME}}/cli/config.go` (presentation)

```go
// Package cli holds {{NAME}}'s CLI-presentation code — rendering resolved
// configuration and other terminal output. The ./cmd wiring layer calls into
// this package and returns its error; presentation logic never lives under
// ./cmd itself.
package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"text/template"

	"{{MODULE}}/internal/templateutil"
	"{{MODULE}}/{{NAME}}"
)

// TemplateFuncHelp returns the aligned help block for the helper functions
// available to a --format template, the same set every template renderer
// exposes. Command help embeds it so the docs cannot drift from
// templateutil.FuncMap.
func TemplateFuncHelp() string {
	return templateutil.FuncHelp()
}

// RenderConfig writes the resolved configuration to w.
//
// With format == "" it writes indented JSON. Otherwise format is parsed as a Go
// text/template and executed against cfg (field paths use the Go field names,
// e.g. {{.Addr}}); it sees the shared templateutil.FuncMap helpers (json, ...).
// Either form is terminated with a trailing newline. A malformed or failing
// template is returned as an error attributed to the --format flag.
func RenderConfig(w io.Writer, cfg {{NAME}}.Config, format string) error {
	if format != "" {
		tmpl, err := template.New("config").
			Funcs(templateutil.FuncMap()).
			Parse(format)
		if err != nil {
			return fmt.Errorf("--format: %w", err)
		}
		if err := tmpl.Execute(w, cfg); err != nil {
			return fmt.Errorf("--format: %w", err)
		}
		fmt.Fprintln(w)
		return nil
	}

	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	fmt.Fprintln(w, string(b))
	return nil
}
```

## `internal/templateutil/templateutil.go` (shared template funcs)

Generic and reusable — no project identifiers. `json` is the baseline (nearly every template needs it); add project-specific helpers (`env`, `quote`, `which`, …) to **both** `FuncMap` and `FuncDocs`, which a test keeps in lockstep.

```go
// Package templateutil centralizes the [text/template] helpers shared by every
// template-rendering call site (the config subcommand's --format, and any other
// renderer a project adds). One func map means every template sees the same
// functions; one FuncDocs means the help text cannot drift.
package templateutil

import (
	"encoding/json"
	"fmt"
	"strings"
	"text/template"
)

// FuncMap returns the template function map shared across the project's template
// renderers. A fresh map is returned on each call so callers may mutate it
// without affecting one another.
//
//	json VALUE   → VALUE marshaled as indented JSON
//
// Almost every consumer needs json at minimum (dump a sub-value); add
// project-specific helpers (env, quote, which, ...) here and document each in
// FuncDocs.
func FuncMap() template.FuncMap {
	return template.FuncMap{
		"json": JSON,
	}
}

// FuncDoc documents a single helper exposed by FuncMap.
type FuncDoc struct {
	Name  string // bare function name as registered in FuncMap
	Usage string // name plus argument placeholders, e.g. "json VALUE"
	Desc  string // one-line human description
}

// FuncDocs returns documentation for every helper in FuncMap, in a stable
// display order. It is the single source of truth behind FuncHelp and the
// command help text; keep it in sync with FuncMap (guarded by a test).
func FuncDocs() []FuncDoc {
	return []FuncDoc{
		{Name: "json", Usage: "json VALUE", Desc: "VALUE marshaled as indented JSON"},
	}
}

// FuncHelp renders FuncDocs as an aligned, indented block for embedding in
// command help text. Each line is "  <usage>  <desc>" with the usage column
// padded to a common width; the block ends with a trailing newline.
func FuncHelp() string {
	docs := FuncDocs()
	width := 0
	for _, d := range docs {
		width = max(width, len(d.Usage))
	}
	var b strings.Builder
	for _, d := range docs {
		fmt.Fprintf(&b, "  %-*s  %s\n", width, d.Usage, d.Desc)
	}
	return b.String()
}

// JSON marshals v as indented JSON. Handy in a --format template to dump a
// sub-struct, e.g. {{ json .Server }}.
func JSON(v any) (string, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return "", err
	}
	return string(b), nil
}
```

Notes:

- **`--format`** renders against the `Config` value with Go `text/template` and the shared helpers: e.g. `-f '{{.Port}}'` prints just the port, `-f '{{ json .Server }}'` dumps a sub-struct as JSON. An empty format string prints indented JSON (which is why `Config` carries JSON tags).

  The default output stays **JSON even in a YAML project** — it needs no extra dependency and is valid YAML; swap `json.MarshalIndent` for `yaml.Marshal` in `RenderConfig` if you prefer YAML output.

- **What it shows**: the `defaults < file < env` layers — _not_ a specific service command's flag overrides, which are applied per-command in that command's run function.
- **`templateutil` is `internal` and shared.** It is the one place template helpers live, so every renderer exposes the same funcs. `FuncMap` ↔ `FuncDocs` are kept in lockstep by a test in `templateutil_test.go`.
  The test asserts that the set of `FuncMap()` keys equals the set of `FuncDocs()` names, with no duplicate name and no empty `Usage` or `Desc`.
- **Secrets**: if `Config` carries credentials, give it a `MarshalJSON` that redacts them (or omit those fields) — rendering prints to stdout, and the `json` helper routes through the marshaler too.
- If the project name is not a valid Go identifier, the `<name-without-separator>` directory is already its sanitized form (see [layout.md › Package name](layout.md#package-name-name-without-separator)), so the imports need no alias — `import "{{MODULE}}/mytool"` and `"{{MODULE}}/mytool/cli"`.
