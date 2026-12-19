# Versioning & release

Each Go module pins its version in `internal/zzscaffolding/libver/libver.go` as `const Version`.
The module root package exposes it through `version.go`, and the binary prints it through `internal/zzscaffolding/versioninfo`.
`kama ver bump`, run through `just` tasks, rewrites the constant, commits, tags, and pushes. `kama ver ls` lists the modules, their versions, and their tags.

Read this when cutting a release, wiring version output, or touching `const Version`.

Cobra interface: `libver`, `versioninfo`, the root `version.go`, the `justfile`, and the `version` subcommand are mandatory.
Std interface and library-only projects: they are optional and come together with `libver` (see [cli-std.md › Optional pieces](cli-std.md#optional-pieces)).

## Contents

- [Overview](#overview)
- [`internal/zzscaffolding/libver`](#internalzzscaffoldinglibver)
- [Module-root `version.go`](#module-root-versiongo)
- [`internal/zzscaffolding/versioninfo`](#internalzzscaffoldingversioninfo)
- [Version output](#version-output)
- [`kama ver`](#kama-ver)
  - [`kama ver ls`](#kama-ver-ls)
  - [`kama ver bump`](#kama-ver-bump)
- [`just` tasks](#just-tasks)
  - [Usage](#usage)
  - [`ver.json`](#verjson)
- [Multi-module versions](#multi-module-versions)
  - [Submodule tags](#submodule-tags)
- [Anti-patterns](#anti-patterns)
  - [Cobra version output](#cobra-version-output)

## Overview

A module with `internal/zzscaffolding/libver` carries these pieces:

- `internal/zzscaffolding/libver/libver.go`: the `const Version` source of truth. Copied verbatim.
- `<module-root>/version.go`: the root package's public version API. Written from a template.
  - Every such module exposes `Version()`.
  - A module with a binary also exposes `VersionDetail` and `ReadVersionDetail()`.
- `justfile`: the `tag-release`, `tag-rc`, `tag-experimental`, and `ver` tasks that run `kama ver`.
  A multi-module repository has one `justfile` for all modules. Its release tasks release every changed module in dependency order and pin each module to the versions of its dependencies.
- `.gitignore`: the line `ver.json`, beside the `justfile`. See [`ver.json`](#verjson).

A module with a binary adds two more:

- `internal/zzscaffolding/versioninfo`: the build-info data model and its text / JSON rendering. Copied verbatim.
- Version output: `--version`, `--version-json`, and `version [--json]` under cobra; `-version` and `-version-json` under std.

A module without `internal/zzscaffolding/libver` has none of them.

## `internal/zzscaffolding/libver`

`internal/zzscaffolding/libver/libver.go` declares `const Version` and nothing else.
The path and the package name are fixed, so the file is copied verbatim from `${SKILL-DIR}/helpers/internal/zzscaffolding/libver/libver.go`:

```go
// Package libver pins the module-wide, release-controlled version string.
//
// The file lives at the fixed path internal/zzscaffolding/libver/libver.go
// so a reader always knows where the version is; the package declares
// Version and nothing else. Code outside the module root package reads the
// version through that package's Version function.
package libver

// Version is the human-readable version string for the whole module.
// kama ver bump finds it by the textmod directive below, rewrites it,
// commits, and tags. Run the tasks from the directory holding the justfile:
//
//	just ver ls            # the modules, their versions and their tags
//	just tag-release       # v0.2.0-devel -> tag v0.2.0, then v0.2.1-devel
//	just tag-rc            # v0.2.0-devel -> tag v0.2.0-rc.1, then rc.2, ...
//	just tag-experimental  # v0.2.0-devel -> tag v0.2.0-devel.1, then devel.2, ...
//
// In a multi-module repository, each task releases every changed module in
// dependency order, and "just ver bump --release mytoollib" releases one
// module. Edit by hand only when the release tool is unavailable (e.g.
// cherry-pick of a release commit).
//
//kama:textmod libver, format="ver"
const Version = "v0.0.0-devel"
```

The contract with `kama ver`:

- The directive comment `//kama:textmod libver, format="ver"` sits directly above `const Version = "..."`.
  `kama ver` finds the version by this directive. The file path does not matter to the tool.
- A project whose `libver.go` lacks the directive adds it directly above `const Version`.
- `Version` stays a `const` with a single string literal.
  The release tool rewrites the source and commits it, so a build-time `-ldflags=-X` override is redundant and does not work on a `const`.
  Tests do not swap the value.
- `libver.go` has no imports and no other symbols.
  Build info and rendering live in `internal/zzscaffolding/versioninfo`.
- Only the module root `version.go` imports `internal/zzscaffolding/libver`.
  Every other package reads the version through the root package.

The first version:

- A new project starts at `v0.0.0-devel`, the value the copied file carries.
- When versioning joins an existing project, ask the user for the starting version before writing `const Version`.
  Offer a suggestion read from `git tag`: the development version after the highest release tag, such as `v1.4.1-devel` after `v1.4.0`.
  With no tag, suggest `v0.0.0-devel`.

## Module-root `version.go`

Every module with `internal/zzscaffolding/libver` has a `version.go` in its root package.
It is the module's public version API, and the only importer of `internal/zzscaffolding/libver`.

- A library module exposes only `Version()`.
- A module with a binary carries `internal/zzscaffolding/versioninfo` and also exposes `VersionDetail` and `ReadVersionDetail()`.
  The type and the function cannot share a name. The function therefore carries the `Read` prefix.

Template for a module with a binary:

```go
// Package {{ROOT_PACKAGE}} tells the version of the module {{MODULE}}.
package {{ROOT_PACKAGE}}

import (
	"{{MODULE}}/internal/zzscaffolding/libver"
	"{{MODULE}}/internal/zzscaffolding/versioninfo"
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
- Single-module library-only: `version.go` joins the root package beside `go.mod`.
  When the module has no package beside `go.mod` and keeps all Go code in subdirectories, `version.go` starts the root package there.
  When something blocks that, such as a `main` package or a conflicting file at the module root, ask the user where to put it.
- Multi-module: `<name>lib/version.go` joins `package <name>lib` and exposes only `Version()`.
  `<name>cli/version.go` creates the root package `package <name>cli` of the CLI module and exposes all three symbols.
- Drop the package doc comment from `version.go` when another file of the package already carries one.
- The root package never imports the service package.
  The service package may import the root package to read its own version.

Import rule:

- `commands/version.go` (cobra) and `main.go` (std) import their own module's root package under the alias `root`: `root "{{MODULE}}"`.
  In a single-module layout the service package shares the package name. The alias keeps `root.ReadVersionDetail()` apart from it.
- They read the version through `root`. They do not import `internal/zzscaffolding/libver` or `internal/zzscaffolding/versioninfo`.
- Code that imports `<name>lib` as the service package keeps the plain `<name>lib` name.

## `internal/zzscaffolding/versioninfo`

`internal/zzscaffolding/versioninfo` owns the version data model and its rendering.
It is copied verbatim from `${SKILL-DIR}/helpers/internal/zzscaffolding/versioninfo/` (source and test) into every module with a binary.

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

## `kama ver`

`kama ver` is the release tool. It has two subcommands: `ls` and `bump`.
It is an external Go program run with `go run`, so the project carries no release code and no release scripts.
Run it through the [`just` tasks](#just-tasks), from the repository root.

How it sees a repository:

- It looks for `go.mod` below the working directory. It skips `vendor`, `testdata`, and directories whose name starts with a dot or an underscore.
- A module carries its version in the `//kama:textmod libver, format="ver"` directive among its packages.
- A module is tagged `<module-dir>/<version>`, or `<version>` for the module at the repository root.
- A module depends on another module of the repository when its `go.mod` requires that module path. Modules come dependencies first.
- A module is updated when its files differ from those at its highest tag, or when it has no tag.
  The file holding the version does not count, and the files of nested modules do not count.
- It leaves out a module whose module path cannot be fetched over the network, such as `example.com/...` or a path whose first element has no dot.
  `--exclude <pattern>` leaves out the directories that match.

### `kama ver ls`

`kama ver ls` lists the modules. It changes nothing.

```
$ just ver ls
mytoollib  v0.2.1-devel  tagged v0.2.0  updated
mytoolcli  v0.2.1-devel  tagged v0.2.0           deps mytoollib
```

The columns are the directory, the version in the source, the highest tag, `updated`, and the dependencies inside the repository.

- Run it before a release to see which modules `kama ver bump` selects.
- `--format json` prints the document that `kama ver bump --input` reads.

### `kama ver bump`

`kama ver bump` releases modules, dependencies first.

Which modules it bumps:

- No argument: every updated module with a version, and every module with a version that depends on one, directly or transitively.
- `<module-dir>...`: exactly those modules. `kama ver bump --release mytoollib` tags `mytoollib/v0.2.0`.
- `--input <json|path|->`: the modules of a version document, in the shape `kama ver ls --format json` prints.
  An entry with a `ver` and without `"update": true` is set to that version. Any other entry is bumped by the flags.

What it does:

1. It checks every module for an unfinished run, then requires a clean work tree, a branch, and absent tags.
2. For each module, it pins the dependencies inside the repository:
   one `go get` naming every `<path>@<version>`, then `go mod tidy`, both with `GOWORK=off`.
   One commit holds the result: `📦(<module-dir>): pin <dep-dir> at <version>`, with the dependencies joined by commas, as in `pin lib at v0.1.0, util at v0.2.0`.
   A dependency bumped earlier in the run is pinned at its new tag. Any other dependency is pinned at its highest tag when the module requires a lower version.
3. It rewrites `const Version` and commits.
   - A development version (pre-release `devel` or `devel.<n>`) gets the commit `👷: start <tag> development cycle` and no tag,
     unless `--target prerelease` or `--target rc` produced it.
   - Any other version gets a release commit and an annotated tag. The subject depends on the pre-release:
     - none: `🔖: release <tag>`.
     - `rc`, `rc.<n>`, `rc<n>`: `🔖: release candidate <tag>`.
     - anything else, `devel.<n>` from `--target prerelease` included: `🔖: experimental <tag>`.
4. After a final release (no pre-release), it rewrites the version to the next development version and commits again.
   The next version is patch + 1 with the `-devel` suffix.
5. It pushes the branch and the tag to the remote in one atomic push per module, unless `--skip-push` is given.

When a step fails, it stops and undoes nothing.
It prints the modules finished, the commands that finish or undo the stopped module, and the command that continues with the modules not started.

Flags:

- `--target major|minor|patch|extra|prerelease|rc` increments that component.
  `major`, `minor`, `patch`, and `extra` keep the pre-release. `prerelease` increments its last numeric identifier, or appends `.1`.
  The result of `prerelease` is always committed as a release and tagged.
  `rc` sets the pre-release to the next release candidate: `rc.<n+1>` from `rc.<n>`, and `rc.1` from any other pre-release. Its result is always tagged, and it excludes `--release`.
- `--release` drops the pre-release and build metadata, after `--target` if given.
  On `vX.Y.Z-devel`, `--release` alone gives `vX.Y.Z`.
- `--input` gives exact versions. `kama ver bump --input '{"mytoolcli": {"ver": "v1.0.0"}}'` sets one module to `v1.0.0`.
- `--dry-run` prints the plan of every module and changes nothing.
- `--no-commit` only rewrites the versions and pins nothing.
- `--skip-push` commits and tags locally without pushing.
  It fails when a module pins a dependency bumped in the same run, because `go get` fetches the pin from the remote.
- `--remote` (default `origin`), `--id` (default `libver`), `--devel-suffix` (default `devel`), `--exclude`, and `--max-depth` (default 10) change the defaults.

The bump starts from the greater of the version in the source and the highest tag.
The source keeps a tagged pre-release version until the next bump. No development cycle commit follows a pre-release.
A full cycle:

```sh
just ver ls             # see which modules changed
just tag-experimental   # v0.2.0-devel   -> tags v0.2.0-devel.1
just tag-rc             # v0.2.0-devel.1 -> tags v0.2.0-rc.1
just tag-rc             # v0.2.0-rc.1    -> tags v0.2.0-rc.2
just tag-release        # v0.2.0-rc.2    -> tags v0.2.0, then commits v0.2.1-devel
```

## `just` tasks

The release tasks live in a `justfile` at the repository root.
Single-module and multi-module repositories use the same block, because `kama ver` finds the modules itself.
When the project already has a `justfile`, add the recipes to it. Never add a Makefile.

`{{kama}}` and `{{args}}` are `just` interpolations. Leave them as they are.
The `kama` variable holds the only pin. Update it in that one variable.

Copy this block verbatim:

```just
kama := "go run github.com/ngicks/kama/kamacli/cmd/kama@v0.0.2"

# Tag a final release of every changed module, then start the next development cycles.
tag-release *args:
    {{kama}} ver bump --release {{args}}

# Tag a release candidate of every changed module: rc.1, or the next rc.N.
tag-rc *args:
    {{kama}} ver bump --target rc {{args}}

# Tag an experimental version of every changed module: increment the pre-release.
tag-experimental *args:
    {{kama}} ver bump --target prerelease {{args}}

# The ver recipe takes positional-arguments so that args reach the shell as
# "$@": JSON given to --input keeps its quotes and spaces.

# List or bump versions with kama ver, as in `just ver ls` or `just ver bump --dry-run --release`.
[positional-arguments]
ver *args:
    {{kama}} ver "$@"
```

- Every recipe is one thin `kama ver` call, with no version arithmetic and no pin logic.
- Every recipe passes its arguments through: `just tag-release --dry-run`, `just tag-release mytoollib`, `just ver bump --target minor --release`.

### Usage

- `just ver ls`: list the modules, their versions, their tags, and which ones changed.
- `just tag-release`: tag `vX.Y.Z` from `vX.Y.Z-devel` or from a pre-release of it, then start `vX.Y.(Z+1)-devel`.
- `just tag-rc`: tag `vX.Y.Z-rc.1`, or `vX.Y.Z-rc.(N+1)` from `vX.Y.Z-rc.N`.
- `just tag-experimental`: tag `vX.Y.Z-devel.1` from `vX.Y.Z-devel`, then `devel.2`.
  It increments any pre-release, so on `vX.Y.Z-rc.1` it tags `vX.Y.Z-rc.2`.
- `just ver bump --target minor --release`: release the next minor version.
- A task without a module directory releases only the modules that changed since their tag, and their dependents.
  It releases nothing when no module changed. Name the module directory to release it anyway.

### `ver.json`

`ver.json` is the version document of a release with hand-picked versions.
`just ver ls --format json` prints it, and `just ver bump --input` reads it:

```sh
just ver ls --format json > ver.json
# Edit ver.json: set "ver" and remove "update": true for an exact version.
just ver bump --input ver.json --target patch
```

- `just` prints the recipe line to the standard error, so the redirect captures the document alone.
- An entry that keeps `"update": true` is bumped by the flags. An entry with a `ver` and without it is set to that version.
- Do not give a document again after a run that released a module it marks `"update": true`. The run would bump that module again.

`.gitignore` beside the `justfile` holds the line `ver.json`:

```gitignore
ver.json
```

- `kama ver bump` requires a clean work tree. An untracked `ver.json` makes the tree dirty, and the bump that reads it then refuses to run.
- The document describes one release and goes stale after it, so it is never committed.
- Add the line when `.gitignore` exists. Create the file with that one line otherwise.

## Multi-module versions

In a multi-module repository every module carries its own version and its own tags.

- Each module carries its own `internal/zzscaffolding/libver/libver.go` with its own `const Version` and directive.
  Copy it with `copy_helper.sh <module-root>` (or `--only libver,...`) once per module.
- Each module has its own root `version.go`: `<name>lib/version.go` exposes `Version()`; `<name>cli/version.go` also exposes `VersionDetail` and `ReadVersionDetail()`.
- The CLI's version output reports the CLI module's own version.
  The commit in `versioninfo` identifies the library code built into the binary.
- One `justfile` at the repository root serves every module.
  `just tag-release` releases the library module, pins the CLI module to the new library tag, then releases the CLI module.
  The procedure and its recovery steps live in [multi-module.md › Release order](multi-module.md#release-order).

### Submodule tags

A module below the repository root tags with its directory as the prefix: `<name>lib/v0.2.0`, `nested/dir/v0.2.0`.
`go list -m <module>@v0.2.0` resolves the prefixed tag.

- A positional argument of `kama ver bump` names the directory: `just tag-release <name>lib` tags `<name>lib/v0.2.0`.
- The tag and the commit messages carry the prefix.
- `const Version` holds the bare version (`v0.2.0`). The package does not know its directory.
- `kama ver` searches the packages of that module for the directive, so the module keeps its own `internal/zzscaffolding/libver/libver.go`.

## Anti-patterns

- **Hand-editing `const Version = "..."` outside a release.** Use the `just tag-*` tasks. Manual edits drift from the tag and commit pair the tool produces.
- **Renaming `Version`, switching it to `var`, or dropping the `//kama:textmod libver, format="ver"` directive.** `kama ver` finds the version by the directive above a single `const Version = "..."`.
- **Adding anything beyond `const Version` to `internal/zzscaffolding/libver/libver.go`.** The package pins one constant at one fixed path, with no imports and no other symbols.

  Build info and rendering live in `internal/zzscaffolding/versioninfo`. The public API lives in the root `version.go`.
- **Importing `internal/zzscaffolding/libver` or `internal/zzscaffolding/versioninfo` outside the root `version.go`.** Every other package reads the version through `root.Version()` or `root.ReadVersionDetail()`.
- **Putting the version API in the service package of a single-module project.** It goes in the module-root `version.go`, which never imports the service package.
- **Importing the module root package without the `root` alias in `commands/version.go` or a std `main.go`.** The alias keeps it apart from the service package of the same name.
- **Pinning a module of the repository by hand before a release.** `kama ver bump` pins each module to its dependencies and commits the pin. A hand-run `go get` skips or misorders that step.
  The first release of a multi-module repository is the one exception. See [multi-module.md › Release order](multi-module.md#release-order).
- **Writing version arithmetic or pin steps into the `justfile`.** The recipes stay one `kama ver` call each.
- **Committing `ver.json`, or leaving it untracked and unignored.** `.gitignore` holds `ver.json`. See [`ver.json`](#verjson).
- **Pinning kama in more than one place.** The `kama` variable of the `justfile` holds the only pin.
- **Sharing one `libver` across modules.** Each module has its own `internal/zzscaffolding/libver/libver.go`, its own root `version.go`, and its own tags.

### Cobra version output

- **Putting version printing under any other subcommand or in `main.go`.** Version output lives in `runVersion` only.

  The root `--version` and `--version-json` flags dispatch into `runVersion` from the root `RunE` closure. They are not copies.

- **Formatting version fields in `commands/`.** `runVersion` calls `WriteText` or `WriteJSON` on `root.ReadVersionDetail()`; the format belongs to `internal/zzscaffolding/versioninfo`.
- **Making `--version` or `--version-json` persistent.** Both are local flags on the root command.

  `mytool serve --version` is intentionally an unknown-flag error; only `mytool --version`, `mytool --version-json`, and `mytool version [--json]` print the version.
