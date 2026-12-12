# External command wrappers (`internal/commwrap/`)

A wrapper package mirrors the command line of one external command.
It lives at `internal/commwrap/<command-name>cli/` (`skopeo` → `internal/commwrap/skopeocli/`, `package skopeocli`).
Each wrapped subcommand is one file, one copied help text, one option struct, and one method.

- Wrap only the subcommands the project calls.
- Give a wrapped subcommand every flag its help text lists.
- Copy the help text from the installed binary. Never write it from memory.
- Record the command version the package was checked against.
- Mark everything that a later version introduced with an `Added in` comment.

## Contents

- [Package layout](#package-layout)
- [Command file order](#command-file-order)
- [Options and arguments](#options-and-arguments)
- [Results](#results)
- [Version tracking](#version-tracking)
- [Add a wrapper](#add-a-wrapper)
- [Re-scaffold against a new version](#re-scaffold-against-a-new-version)
- [Tests](#tests)
- [Templates](#templates)
- [Anti-patterns](#anti-patterns)

## Package layout

```
internal/commwrap/
└── <command-name>cli/
    ├── shell.go                 # package doc with the checked version; ShellOut, GlobalOption, CmdError, argv
    ├── <sub>.go                 # one per wrapped subcommand
    ├── <sub>_<child>.go         # one per wrapped nested subcommand
    ├── args_test.go             # table tests for every args()
    ├── parse_test.go            # table tests for every parser
    └── live_test.go             # tests against the real binary; skipped when it is missing
```

- `<command-name>` follows the no-separator rule: `docker-compose` → `dockercomposecli/`.
- `shell.go` holds everything that is not one subcommand:
  - `ShellOut` with `Path`, `Global`, `Env`, and `Dir`;
  - `GlobalOption`, the flags that precede the subcommand;
  - `CmdError`;
  - the unexported `argv` type and the package-wide parsing helpers.
- The wrapper never reads the process environment for the command's own variables.
  The caller passes the environment through `ShellOut.Env`.
- One file holds one subcommand and one exported method on `*ShellOut`.
  - The file name is the subcommand path. `_` joins the levels and hyphens stay: `list-tags.go`, `action_new-pane.go`.
  - The method name keeps the whole path: `ListTags`, `ActionNewPane`.
  - A trailing `_`-segment that is a `$GOOS`, a `$GOARCH`, or `test` gets a `zz` prefix in the file name only: `image_test.go` → `image_zztest.go`.
    Go would otherwise apply an implicit build constraint.
- Other packages import the wrapper. They never call `os/exec` for that command themselves.
- Multi-module: the package lives in the `internal/commwrap/` of the module whose code runs the command.

## Command file order

Every command file follows this order:

1. A free-floating comment that copies the subcommand's help text verbatim.
   A blank line follows it, so it does not become a doc comment.
2. The option types: `<Method>Option`, and any shared option struct this subcommand is the origin of.
3. The result types.
4. The method.
5. Unexported helpers.

The help text comes from the installed binary:

- `<command> <sub> --help` for a command that prints help;
- the subcommand's section of the man page for a command that documents itself there (`MANWIDTH=90 MANPAGER=cat man --nh --nj <command>`).

Use one source per package and keep it across re-scaffolds, so the copied text diffs cleanly.

## Options and arguments

- All flags go in `<Method>Option`. Positional arguments are method parameters.
- Every flag the help text lists gets a field, used or not.
  - The field comment names the flag: `// Cwd is --cwd.`
  - Add a second sentence only for a fact the help text leaves out.
  - Leave out `--help` and `--version`.
- A flag the help text omits but the binary accepts gets a one-line comment that says why the field exists.
- Omit the option struct when the subcommand has no flags, or when the method forces all of them (for example `--all --json`).
- Flags that the command defines once and reuses on other subcommands are shared by embedding.
  The struct lives in the file of the subcommand that the documentation defines it on.
- Build arguments value-style, like `append`:
  - `func (a argv) flag(name string, on bool) argv`
  - `func (o XOption) args(a argv) argv`
  - Write one method chain with a direct `return`. Do not repeat `a = a.flag(...)`.
  - Never call a helper without using its result. The flag would be silently lost.
- Spell an option as `--name=value` when the command accepts that form.
  A value that starts with `-` then cannot be taken for a flag.
- Empty strings, `false`, and nil pointers emit nothing. Use a pointer field for a flag whose zero value differs from "not set".
- Put a trailing command after `--`.

## Results

- A method that returns data owns the output format flags and parses the output into a typed result.
  - Prefer a machine-readable format (`--format json`, `--json`) and force it inside the method.
  - The caller never passes a format string and never parses stdout.
- A method with no meaningful output returns only `error`.
- An interactive or long-running subcommand returns an unstarted `*exec.Cmd`. The caller wires stdio and starts it.
- Every failure is a `*CmdError` that carries the full argument list, the trimmed stderr, and the underlying error.

Check command facts against the real binary before encoding them: output formats, exit codes, quoting, and flags that are rejected or undocumented.

## Version tracking

The package records which version of the command it mirrors.

- The package doc comment in `shell.go` carries one line: `// Checked against <command> <version>.`
  - `<version>` is the output of the command's version flag at the time of the check.
  - Everything in the package without an `Added in` comment exists in the version of the first scaffold.
- A subcommand or flag that a later version introduced carries an `Added in` comment.
  - On a flag, the sentence follows the flag name: `// Sign is --sign. Added in v1.18.0.`
  - On a subcommand, the sentence ends the method's doc comment.
- Find the exact version in this order:
  1. the release notes or changelog of the command;
  2. the API reference, when the command has one (for a Go tool, the documentation on pkg.go.dev per version);
  3. neither names the version → write the interval between the last checked version and the current one: `// Added in (v1.16.1, v1.18.0].`
- Never write a single version that the sources do not confirm.

## Add a wrapper

1. Run the command's version flag.
   - A new package: write the version into the `Checked against` line.
   - An existing package checked against another version: run [Re-scaffold against a new version](#re-scaffold-against-a-new-version) first.
2. Copy the subcommand's help text from the installed binary.
3. Write the file in the [command file order](#command-file-order).
4. Probe the real binary for the output format and the exit codes before writing a parser.
5. Add table tests for the new `args()` and the new parser, and extend `live_test.go`.
6. Replace the call site's `os/exec` use with the new method.

A subcommand that did not exist in the checked version takes an `Added in` comment. See [Version tracking](#version-tracking).

## Re-scaffold against a new version

Run this when the installed command is newer than the `Checked against` line.

1. Read the last checked version from `shell.go` and the current version from the binary.
2. For each command file, fetch the current help text and diff it against the copied comment.
3. Apply each difference:
   - **New flag** → add the field with an `Added in` comment, add its `args()` line, and add a test row.
   - **Changed description** → update the copied help text. Update a field comment only when the behaviour changed.
   - **Removed or renamed flag** → stop and ask the user. Callers may still set the field.
   - **Removed subcommand** → stop and ask the user.
4. Re-fetch the global help text and apply the same rules to `GlobalOption`.
5. Do not add wrappers for new subcommands that the project does not call. Report them to the user.
6. Replace the copied help text with the current one, then update the `Checked against` line.
7. Run the tests, including the live tests.

Resolve each `Added in` version by the lookup order in [Version tracking](#version-tracking) before writing the comment.

## Tests

- Table tests cover the `args()` of every option struct and every parser.
  - Point `ShellOut.Path` at a stub executable that records its arguments, and compare the recorded list.
- Live tests in `live_test.go` run the real binary.
  - They skip when the binary is missing.
  - They use private state (a temporary directory, a private socket, a uniquely named session) and always clean it up.

## Templates

`{{command}}` is the verbatim command name and `{{pkg}}` is the package name (`skopeo`, `skopeocli`).

### `shell.go`

```go
// Package {{pkg}} wraps the {{command}} command line interface.
//
// Checked against {{command}} {{version}}.
//
// Every {{command}} subcommand wrapped here lives in its own file named after
// the subcommand path and is exposed as one method on [ShellOut] whose name
// keeps the whole path. Flags of a subcommand are gathered in <Method>Option,
// positional arguments are method parameters, and output is parsed into typed
// results where {{command}} prints something meaningful.
package {{pkg}}

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// ShellOut runs {{command}} as a child process.
// The zero value runs "{{command}}" from PATH, inheriting the environment and
// working directory of the current process.
type ShellOut struct {
	// Path is the {{command}} executable. Empty means "{{command}}".
	Path string
	// Global holds flags placed before the subcommand name.
	Global GlobalOption
	// Env is the environment of the {{command}} process. Nil inherits the current one.
	Env []string
	// Dir is the working directory of the {{command}} process. Empty inherits the current one.
	Dir string
}

// GlobalOption holds the {{command}} flags that precede the subcommand.
type GlobalOption struct {
	// TODO: one field per global flag of the help text.
}

func (o GlobalOption) args(a argv) argv {
	return a
}

// CmdError is returned when {{command}} exits unsuccessfully or cannot be started.
type CmdError struct {
	// Args is the full argument list {{command}} was invoked with, global flags included.
	Args []string
	// Stderr is what {{command}} wrote to stderr, with surrounding white space trimmed.
	Stderr string
	Err    error
}

func (e *CmdError) Error() string {
	if e.Stderr == "" {
		return fmt.Sprintf("{{command}} %s: %v", strings.Join(e.Args, " "), e.Err)
	}
	return fmt.Sprintf("{{command}} %s: %v: %s", strings.Join(e.Args, " "), e.Err, e.Stderr)
}

func (e *CmdError) Unwrap() error {
	return e.Err
}

// ExitCode returns the exit status of {{command}}, or -1 if it did not exit normally.
func (e *CmdError) ExitCode() int {
	if exitErr, ok := errors.AsType[*exec.ExitError](e.Err); ok {
		return exitErr.ExitCode()
	}
	return -1
}

func (s *ShellOut) command(ctx context.Context, args ...string) *exec.Cmd {
	path := s.Path
	if path == "" {
		path = "{{command}}"
	}
	full := s.Global.args(argv{})
	full = append(full, args...)
	cmd := exec.CommandContext(ctx, path, full...)
	cmd.Env = s.Env
	cmd.Dir = s.Dir
	return cmd
}

// run runs {{command}} to completion and returns its stdout as is.
func (s *ShellOut) run(ctx context.Context, args ...string) (string, error) {
	cmd := s.command(ctx, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", &CmdError{
			Args:   cmd.Args[1:],
			Stderr: strings.TrimSpace(stderr.String()),
			Err:    err,
		}
	}
	return stdout.String(), nil
}

// argv accumulates command line arguments.
// Empty values and false flags are omitted, which matches the defaults of {{command}}.
type argv []string

func (a argv) flag(name string, on bool) argv {
	if on {
		a = append(a, name)
	}
	return a
}

func (a argv) value(name, v string) argv {
	if v != "" {
		a = append(a, name+"="+v)
	}
	return a
}

func (a argv) int(name string, v *int) argv {
	if v != nil {
		a = append(a, name+"="+strconv.Itoa(*v))
	}
	return a
}

func (a argv) positional(args ...string) argv {
	return append(a, args...)
}

// trailing appends an optional trailing command after "--",
// so its arguments are not parsed as {{command}} flags.
func (a argv) trailing(command []string) argv {
	if len(command) > 0 {
		a = append(a, "--")
		a = append(a, command...)
	}
	return a
}
```

- `errors.AsType` needs Go 1.26. Use `errors.As` in a module on an older Go version.
- Add an `argv` helper per further value kind the flags need (`bool(name string, v *bool)`, a repeated `values(name string, vs []string)`).

### A command file

The shape below uses a placeholder subcommand. Real files carry the real help text.

```go
package {{pkg}}

import "context"

// <the help text of "{{command}} {{sub}}", copied verbatim, one "// " per line>

type {{Sub}}Option struct {
	// All is --all.
	All bool
	// Format is --format. Added in v1.18.0.
	Format string
	// Retry is --retry. Added in (v1.16.1, v1.18.0].
	Retry *int
}

// {{Sub}} runs {{sub}}.
func (s *ShellOut) {{Sub}}(ctx context.Context, target string, opt {{Sub}}Option) error {
	_, err := s.run(ctx, opt.args(argv{"{{sub}}"}).positional(target)...)
	return err
}

func (o {{Sub}}Option) args(a argv) argv {
	return a.
		flag("--all", o.All).
		value("--format", o.Format).
		int("--retry", o.Retry)
}
```

## Anti-patterns

- **Writing the help text or the flag list from memory.** Copy both from the installed binary.
- **Calling `os/exec` for the command outside its wrapper package.** Add a method to the wrapper.
- **Wrapping subcommands the project does not call.** The package grows with the call sites.
- **Wrapping a subcommand with only the flags in use.** Every listed flag gets a field, so a re-scaffold diff shows only real changes.
- **Letting the copied help text become a doc comment.** Keep the blank line after it.
- **A package-level flag variable, or one option struct for several subcommands.** Each method takes its own `<Method>Option`; shared flags are embedded.
- **Passing a format string or parsing stdout at the call site.** The method owns both.
- **Writing `Added in <version>` without a source.** Use the interval form when no source confirms the version.
- **Updating the `Checked against` line without diffing every command file.** The line states that the whole package matches that version.
- **Reading the command's environment variables inside the wrapper.** The caller passes them through `Env`.
