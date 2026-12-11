# Versioning & release

Each Go module pins its version in `internal/libver/libver.go` as `const Version`.
The module root package exposes it through `version.go`, and the binary prints it through `internal/versioninfo`.
`kama bump-libver`, run through three `just` tasks, rewrites the constant, commits, tags, and pushes.

Read this when cutting a release, wiring version output, or touching `const Version`.

Cobra interface: `libver`, `versioninfo`, the root `version.go`, the `justfile`, and the `version` subcommand are mandatory.
Std interface and library-only projects: they are optional and come together with `libver` (see [cli-std.md › Optional pieces](cli-std.md#optional-pieces)).

## Contents

- [Overview](#overview)
- [`internal/libver`](#internallibver)
- [Module-root `version.go`](#module-root-versiongo)
- [`internal/versioninfo`](#internalversioninfo)
- [Version output](#version-output)
- [`kama bump-libver`](#kama-bump-libver)
- [`just` tasks](#just-tasks)
- [Multi-module versions](#multi-module-versions)
  - [Submodule tags](#submodule-tags)

## Overview

A module with `internal/libver` carries these pieces:

- `internal/libver/libver.go`: the `const Version` source of truth. Copied verbatim.
- `<module-root>/version.go`: the root package's public version API. Written from a template.
  - Every such module exposes `Version()`.
  - A module with a binary also exposes `VersionDetail` and `ReadVersionDetail()`.
- `justfile`: the `bump-libver`, `bump-prerelease`, and `bump-release` tasks that run `kama bump-libver`.
  A multi-module repository has one `justfile` for all modules.

A module with a binary adds two more:

- `internal/versioninfo`: the build-info data model and its text / JSON rendering. Copied verbatim.
- Version output: `--version`, `--version-json`, and `version [--json]` under cobra; `-version` and `-version-json` under std.

A module without `internal/libver` has none of them.

## `internal/libver`

`internal/libver/libver.go` declares `const Version` and nothing else.
The path and the package name are fixed, so the file is copied verbatim from `${SKILL-DIR}/helpers/internal/libver/libver.go`:

```go
// Package libver pins the module-wide, release-controlled version string.
//
// The file lives at the fixed path internal/libver/libver.go so a reader
// always knows where the version is; the package declares Version and
// nothing else. Code outside the module root package reads the version
// through that package's Version function.
package libver

// Version is the human-readable version string for the whole module.
// kama bump-libver finds it by the textmod directive below, rewrites it,
// commits, and tags. Run the bump from the directory holding the justfile:
//
//	just bump-release     # v0.2.0-devel -> release v0.2.0, then v0.2.1-devel
//	just bump-prerelease  # v0.2.0-rc.1 -> release v0.2.0-rc.2
//
// In a multi-module repository, pass the module directory, such as
// "just bump-release mytoollib". Edit by hand only when the release tool is
// unavailable (e.g. cherry-pick of a release commit).
//
//kama:textmod libver, format="ver"
const Version = "v0.0.0-devel"
```

The contract with `kama bump-libver`:

- The directive comment `//kama:textmod libver, format="ver"` sits directly above `const Version = "..."`.
  `kama bump-libver` finds the version by this directive. The file path does not matter to the tool.
- A project whose `libver.go` lacks the directive adds it directly above `const Version`.
- `Version` stays a `const` with a single string literal.
  The release tool rewrites the source and commits it, so a build-time `-ldflags=-X` override is redundant and does not work on a `const`.
  Tests do not swap the value.
- `libver.go` has no imports and no other symbols.
  Build info and rendering live in `internal/versioninfo`.
- Only the module root `version.go` imports `internal/libver`.
  Every other package reads the version through the root package.

## Module-root `version.go`

Every module with `internal/libver` has a `version.go` in its root package.
It is the module's public version API, and the only importer of `internal/libver`.

- A library module exposes only `Version()`.
- A module with a binary carries `internal/versioninfo` and also exposes `VersionDetail` and `ReadVersionDetail()`.
  The type and the function cannot share a name. The function therefore carries the `Read` prefix.

Template for a module with a binary:

```go
// Package {{ROOT_PACKAGE}} tells the version of the module {{MODULE}}.
package {{ROOT_PACKAGE}}

import (
	"{{MODULE}}/internal/libver"
	"{{MODULE}}/internal/versioninfo"
)

// Version returns the version of the module, such as v0.1.0 or
// v0.1.1-devel.
func Version() string { return libver.Version }

// VersionDetail is the version of the module combined with the build info of
// the running binary. WriteText and WriteJSON render it.
type VersionDetail = versioninfo.Info

// ReadVersionDetail reads the build info of the running binary.
func ReadVersionDetail() VersionDetail { return versioninfo.ReadVersionInfo(libver.Version) }
```

A library module keeps only the `libver` import and `Version()`.

Placement and naming:

- `{{ROOT_PACKAGE}}` is the last element of the module path in no-separator form: `github.com/watage/my-tool` → `package mytool`.
  Skip a trailing major-version element: `github.com/watage/my-tool/v2` → `package mytool`.
- Single-module with a binary: `<module-root>/version.go` is a new root package.
  It holds only the version API, and the service package stays at `<name-without-separator>/`.
  Both packages then carry the same package name.
- Single-module library-only: the root package already exists as `<name-without-separator>.go`, and `version.go` joins it.
- Multi-module: `<name>lib/version.go` joins `package <name>lib` and exposes only `Version()`.
  `<name>cli/version.go` creates the root package `package <name>cli` of the CLI module and exposes all three symbols.
- Drop the package doc comment from `version.go` when another file of the package already carries one.
- The root package never imports the service package.
  The service package may import the root package to read its own version.

Import rule:

- `commands/version.go` (cobra) and `main.go` (std) import their own module's root package under the alias `root`: `root "{{MODULE}}"`.
  In a single-module layout the service package shares the package name. The alias keeps `root.ReadVersionDetail()` apart from it.
- They read the version through `root`. They do not import `internal/libver` or `internal/versioninfo`.
- Code that imports `<name>lib` as the service package keeps the plain `<name>lib` name.

## `internal/versioninfo`

`internal/versioninfo` owns the version data model and its rendering.
It is copied verbatim from `${SKILL-DIR}/helpers/internal/versioninfo/` (source and test) into every module with a binary.

- `type Info` holds `Version`, `Commit`, `CommitTime`, `Modified`, `GoVersion`, and `BuildFlags`.
  - The JSON keys are stable: `version`, `commit`, `commit_time`, `modified`, `go_version`, `build_flags`.
- `type BuildFlag struct { Key, Value string }` with the JSON keys `key` and `value`.
  `debug.BuildSetting` has no JSON tags, so the package does not expose it.
- `ReadVersionInfo(version string) Info` combines the version with `runtime/debug.ReadBuildInfo`.
  - `Commit`, `CommitTime`, and `Modified` come from the `vcs.revision`, `vcs.time`, and `vcs.modified` settings.
  - `BuildFlags` are the settings whose key does not start with `vcs`, in build-info order: `-ldflags`, `-tags`, `CGO_ENABLED`, `GOOS`, and similar.
  - `BuildFlags` is a non-nil empty slice when the build recorded no flag.
- `(Info).WriteText(w io.Writer) error` writes the text form.
- `(Info).WriteJSON(w io.Writer) error` writes indented JSON with a trailing newline.
  It emits `"build_flags": []` when there is no flag. A hand-built `Info` with a nil slice gets the same output.

Callers reach it through the root package's `ReadVersionDetail()`.

## Version output

Every version output renders `root.ReadVersionDetail()` with `WriteText` or `WriteJSON` and writes it to stdout.

### Text form

`WriteText` prints one field per line and one build flag per line:

```
version:     v0.1.0
commit:      0123456789abcdef0123456789abcdef01234567 (modified)
commit time: 2026-12-01T10:00:00Z
go version:  go1.26.0
build flags:
  -ldflags=-s -w
  CGO_ENABLED=1
```

- `commit:` is omitted when the build has no VCS revision. ` (modified)` appears only for a dirty work tree.
- `commit time:` and `go version:` are omitted when empty.
- `build flags:` is always printed. With no flags it is a bare header line.

### JSON form

`WriteJSON` prints every key, even when its value is empty:

```json
{
  "version": "v0.1.0",
  "commit": "0123456789abcdef0123456789abcdef01234567",
  "commit_time": "2026-12-01T10:00:00Z",
  "modified": true,
  "go_version": "go1.26.0",
  "build_flags": [
    {
      "key": "-ldflags",
      "value": "-s -w"
    },
    {
      "key": "CGO_ENABLED",
      "value": "1"
    }
  ]
}
```

### Cobra

- The root command has two local flags: `--version` and `--version-json`. They are mutually exclusive.
- The `version` subcommand has one local flag: `--json`.
- `mytool --version` prints the same bytes as `mytool version`.
  `mytool --version-json` prints the same bytes as `mytool version --json`.
- All four go through one `runVersion(cmd, args, asJSON)` in `commands/version.go`, which writes to `cmd.OutOrStdout()`.
- All three flags are local flags. `mytool serve --version` is an unknown-flag error.
- Templates: [`zz_root.go`](cobra-command-templates.md#cmdnamecommandszz_rootgo) and [`version.go`](cobra-command-templates.md#cmdnamecommandsversiongo).
  Multi-module: the CLI's version output reports the CLI module's version.

### Std

- `main.go` declares `-version` and `-version-json` in its flag block.
- When either is set, `main` calls `printVersion(os.Stdout, *flagVersionJSON)` and returns before validating positional arguments.
- `printVersion` renders `root.ReadVersionDetail()` the same way as the cobra `runVersion`.
- Snippet: [cli-std.md › Version output](cli-std.md#version-output).

## `kama bump-libver`

`kama bump-libver` is the release tool.
It is an external Go program run with `go run`, so the project carries no release code and no release scripts.
Run it through the [`just` tasks](#just-tasks), from the repository root.

What it does:

1. It finds the version by the `//kama:textmod libver, format="ver"` directive among the packages of the module.
2. It computes the new version from the current one and the flags.
3. It requires a clean work tree, a branch, and an absent tag.
4. It rewrites `const Version` and commits.
   - A development version (pre-release `devel` or `devel.<n>`) gets the commit `👷: start <tag> development cycle` and no tag.
   - Any other version gets the commit `🔖: release <tag>` and an annotated tag.
5. After a final release (no pre-release), it rewrites the version to the next development version and commits again.
   The default next version is patch + 1 with the `-devel` suffix.
6. It pushes the branch and the tag to the remote in one atomic push, unless `--skip-push` is given.

When a step fails, it stops, undoes nothing, and prints the commands that finish or undo the run.

Arguments and flags:

- The positional argument is the module directory relative to the repository root. Empty means the root module.
  `kama bump-libver --release mytoollib` tags `mytoollib/v0.2.0`.
- `--target major|minor|patch|extra|prerelease` increments that component.
  `major`, `minor`, `patch`, and `extra` keep the pre-release. `prerelease` increments its last numeric identifier, or appends `.1`.
- `--release` drops the pre-release and build metadata, after `--target` if given.
  On `vX.Y.Z-devel`, `--release` alone gives `vX.Y.Z`.
- `--set <version>` gives the new version directly.
- `--next <version>` gives the development version after a final release.
- `--dry-run` prints the versions and the steps and changes nothing.
- `--no-commit` only rewrites the version.
- `--skip-push` commits and tags locally without pushing.
- `--remote` (default `origin`), `--id` (default `libver`), and `--devel-suffix` (default `devel`) change the defaults.

Pre-release behavior:

- `--target prerelease` on `vX.Y.Z-devel` yields `vX.Y.Z-devel.1`. That is a development version: committed, not tagged.
- `--target prerelease` on `vX.Y.Z-rc.1` yields `vX.Y.Z-rc.2`: committed and tagged.
- `--set vX.Y.Z-rc.1` on a development version commits and tags `vX.Y.Z-rc.1`.
- A tagged test cycle therefore starts with `--set`:

  ```sh
  just bump-libver --set v0.2.0-rc.1   # tags v0.2.0-rc.1
  just bump-prerelease                 # tags v0.2.0-rc.2
  just bump-release                    # tags v0.2.0, then commits v0.2.1-devel
  ```

## `just` tasks

The release tasks live in a `justfile`.
Single-module: the `justfile` sits at the module root. Multi-module: it sits at the repository root.
When the project already has a `justfile`, add the recipes to it. Never add a Makefile.

Copy this block verbatim. `{{kama}}` and `{{args}}` are `just` interpolations. Leave them as they are:

```just
kama := "go run github.com/ngicks/kama/kamacli/cmd/kama@9add1e9ddbd795dced98dba5e89d457b27d130ff"

# Bump the version with kama bump-libver. args pass through.
bump-libver *args:
    {{kama}} bump-libver {{args}}

# Cut a test version.
bump-prerelease *args:
    {{kama}} bump-libver --target prerelease {{args}}

# Cut a release version.
bump-release *args:
    {{kama}} bump-libver --release {{args}}
```

- The `kama` variable holds the only pin. Each recipe is one thin `kama bump-libver` call with no version arithmetic.
- The pin is a commit hash until kama publishes tags. Update it in that one variable.
- Arguments pass through: `just bump-release --dry-run`, `just bump-libver --target minor --release`.

Usage:

- `just bump-release`: release `vX.Y.Z` from `vX.Y.Z-devel`, then start `vX.Y.(Z+1)-devel`.
- `just bump-libver --target minor --release`: release the next minor version.
- `just bump-prerelease`: increment a tagged pre-release such as `rc.1`. See [Pre-release behavior](#kama-bump-libver) for the `-devel` case.

## Multi-module versions

In a multi-module repository every module versions and releases on its own.

- Each module carries its own `internal/libver/libver.go` with its own `const Version` and directive.
  Copy it with `copy_helper.sh <module-root>` (or `--only libver,...`) once per module.
- Each module has its own root `version.go`: `<name>lib/version.go` exposes `Version()`; `<name>cli/version.go` also exposes `VersionDetail` and `ReadVersionDetail()`.
- The CLI's version output reports the CLI module's own version.
  The commit in `versioninfo` identifies the library code built into the binary.
- One `justfile` at the repository root serves every module. The module directory is the argument:
  `just bump-release <name>lib`, `just bump-release <name>cli`.
- Release one module per run. Do not chain the library and the CLI in one recipe.
  The CLI module needs a `go get` and `go mod tidy` step between the two releases.
  The procedure lives in [layout.md › Release order](layout.md#release-order).

### Submodule tags

A module below the repository root tags with its directory as the prefix: `<name>lib/v0.2.0`, `nested/dir/v0.2.0`.
`go list -m <module>@v0.2.0` resolves the prefixed tag.

- The positional argument of `kama bump-libver` names the directory: `just bump-release <name>lib` tags `<name>lib/v0.2.0`.
- The tag and the commit messages carry the prefix.
- `const Version` holds the bare version (`v0.2.0`). The package does not know its directory.
- `kama bump-libver` searches the packages of that module for the directive, so the module keeps its own `internal/libver/libver.go`.
