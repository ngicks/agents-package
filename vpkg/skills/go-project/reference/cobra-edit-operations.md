# `cobra` edit operations

An edit to a cobra command tree is one of the operations below: a change to the subcommand structure, a flag, the command metadata, or completion.
Each entry lists the files and identifiers to touch, and when to ask the user.
Read it before adding, renaming, moving, or removing a subcommand or a flag.
Run the pre-flight checks first, then pick the operation.
The design rules live in [cli-cobra.md](cli-cobra.md) and the names in [cobra-naming.md](cobra-naming.md).

## Contents

- [Subcommand structure](#subcommand-structure)
- [Flag](#flag)
- [Command metadata](#command-metadata)
- [Completion](#completion)

## Subcommand structure

The table below is written for the flat layout. When the target group lives as a `commands/<parent>/` subdirectory (the [subdirectory variant](cobra-naming.md#subdirectory-nested-subcommands-allowed-variant)), apply the same operations inside that directory with the subpackage naming — child file `<child>.go`, unexported wrapper `{{childCamel}}Cmd`, run function `run{{ChildPascal}}`, wiring inside the group's exported `Cmd` — and mirror the project's existing export pattern.

Preserve the existing shape: never flatten a directory-shaped group or split a flat one into directories unless the user explicitly asks.

| Operation                           | Files / actions                                                                                                                                                                                                          | Ask the user when                                                                                                                     |
| ----------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------- |
| Add flat subcommand                 | new `commands/<subcmd>.go` (flat-leaf template); add `{{subCamel}}Cmd(cmd)` call inside `zzRootCmd()` in `commands/zz_root.go` (`{{subCamel}}Cmd(cmd, &flagConfig)` for a leaf that loads config)                                                                                                | Name starts with `co` → [Completion › built-in `completion` prefix collision](#completion)                                            |
| Add nested subcommand               | new `commands/<parent>_<child>.go`; add `{{parentCamel}}{{ChildPascal}}Cmd(cmd)` call inside the parent's wrapper. If parent missing, also write `commands/<parent>.go` and add `{{parentCamel}}Cmd(cmd)` to `zzRootCmd()` | A newly created root-level parent's name starts with `co` → [Completion › built-in `completion` prefix collision](#completion)        |
| Rename subcommand                   | rename file; rename wrapper `{{old}}Cmd` → `{{new}}Cmd`; rename `run{{Old}}` → `run{{New}}`; update the wiring call in the parent wrapper. Search for any external reference (tests, docs, completion)                   | New root-level name starts with `co` → [Completion › built-in `completion` prefix collision](#completion)                             |
| Remove leaf                         | delete file; remove its wiring call from the parent wrapper                                                                                                                                                              | —                                                                                                                                     |
| Remove group                        | delete file + all children; remove the group's wiring call from `zzRootCmd()`                                                                                                                                              | If children exist (cascade vs refuse)                                                                                                 |
| Promote leaf → group                | drop `RunE` from leaf cmd literal; split logic into a new child file; add the new child's wiring call inside the (now-promoted) wrapper                                                                                  | Where original `RunE` body, `Args`, `Aliases`, `Example`, `PreRunE`, `PostRunE`, and flags go (parent persistent / new child / split) |
| Demote group → leaf                 | inline child wiring into parent wrapper; give the cmd a `RunE`                                                                                                                                                           | If children exist (merge / refuse)                                                                                                   |
| Move leaf under different parent    | rename file (`<old-parent>_<name>.go` → `<new-parent>_<name>.go`); rename wrapper and run func; remove the wiring call from the old parent wrapper and add it to the new one                                             | If new parent missing                                                                                                                 |
| Move subtree under different parent | rename every descendant file / wrapper / run func; move every affected wiring call to the appropriate parent wrapper                                                                                                     | If new parent missing                                                                                                                 |

When any of these adds, renames, or moves a nested-leaf file, check its **trailing** segment: if the leaf name is a GOOS / GOARCH / `test` token (`foo_windows.go`, `db_linux_amd64.go`, `db_test.go`) the file picks up an implicit build constraint and the command silently drops out of other-platform builds. `zz`-prefix the offending trailing segment in the file name only — `foo_windows.go` → `foo_zzwindows.go` — keeping the wrapper / run-func / `Use:` names intact. See [Build-constraint suffix collisions](cobra-naming.md#build-constraint-suffix-collisions-in-leaf-file-names).

## Flag

| Operation                               | Files / actions                                                                                                                                                                                                                                                                               |
| --------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Add                                     | extend the local `var (...)` block in the target wrapper; bind via `cmd.Flags().<Type>Var(&flag, ...)` or `cmd.PersistentFlags().<Type>Var(...)`; if `run{{Name}}` consumes it, switch `RunE` to a closure adapter and add the parameter to `run{{Name}}`                                     |
| Remove                                  | drop from the `var` block; remove the binding call; remove the parameter from `run{{Name}}` and update the closure adapter (revert to direct reference if no flags remain)                                                                                                                    |
| Rename                                  | flag-name string + Go identifier in `var` block; binding call; closure adapter (if any); `run{{Name}}` parameter. Check `Flags().Lookup`, `Flag(name)`, `LocalFlags()`, `InheritedFlags()`, `BindPFlag`/Viper bindings, env-var names, `RegisterFlagCompletionFunc`, tests, READMEs, examples |
| Change type                             | update the `var` declaration; switch the binding to the corresponding `<Type>Var`; update the `run{{Name}}` parameter type                                                                                                                                                                    |
| Change default / shorthand / usage text | update the binding call arguments                                                                                                                                                                                                                                                             |
| Move scope (persistent ↔ local)         | move both the `var` declaration and the binding call to the appropriate command's wrapper, and use `Flags()` vs `PersistentFlags()`. When a parent's persistent flag must reach a child's run func, pass `&flag` as an extra parameter to the child wrapper; bundle into one unexported struct in the parent's file once the shared set outgrows ~3 flags (see [Wrappers, run functions & wiring](cli-cobra.md#wrappers-run-functions--wiring)) |
| Mark required / hidden / deprecated     | call `cmd.MarkFlagRequired(name)` / `cmd.Flags().MarkHidden(name)` / `cmd.Flags().MarkDeprecated(name, "msg")` inside the wrapper, after binding the flag                                                                                                                                     |

## Command metadata

`Use`, `Short`, `Long`, `Example`, `Aliases`, `Annotations`, `SuggestFor`, `Hidden`, `Deprecated` — edit the `cobra.Command` literal inside the wrapper.

`PreRunE`, `PostRunE`, `PersistentPreRunE`, `PersistentPostRunE` — set on the `cobra.Command` literal; assign a named function (`preRun{{Name}}`, `postRun{{Name}}`) defined in the same file.
A subcommand never sets `PersistentPreRun` / `PersistentPreRunE`: cobra runs only the nearest one, so it would skip the root hook that builds the logger ([logging.md](logging.md#cmdnamecommandszz_loggergo)).

Use a closure adapter to forward captured flag values when needed, mirroring the `RunE` rule.

## Completion

- **Positional-argument completion**: set `ValidArgsFunction` (dynamic), `ValidArgs` (static slice), or `cobra.FixedCompletions(...)` on the `cobra.Command` literal inside the wrapper.

  The stub leaf templates leave this as a TODO — fill it to match the command's `Args`: use `cobra.NoFileCompletions` when the command takes no completable positional args (so the shell does not fall back to file completion), otherwise supply real completions.

  `ValidArgs` and `ValidArgsFunction` are mutually exclusive; Cobra reports an error when both are set.
- **Flag-value completion**: call `cmd.RegisterFlagCompletionFunc(name, fn)` inside the wrapper, after binding the flag.
- **Built-in `completion` prefix collision**: when an operation gives the **root** command a subcommand whose name starts with `co`, shell completion of that name now competes with the auto-generated `completion` subcommand (typing `<cli> co<TAB>` no longer completes uniquely).

  Ask the user whether to hide the built-in command from help and completion — use `AskUserQuestion` when the tool is available, otherwise ask as a plain question in the response.

  Hiding means setting on the root literal in `commands/zz_root.go`:

  ```go
  CompletionOptions: cobra.CompletionOptions{HiddenDefaultCmd: true},
  ```

  `<cli> completion <shell>` still works; the command is only dropped from help output and completion suggestions.

  **Skip the question** when the root literal already sets `CompletionOptions.HiddenDefaultCmd` or `CompletionOptions.DisableDefaultCmd`.
