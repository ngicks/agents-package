---
name: go-review-checklist
description: "Use this to review your change if you have edited Go code."
---

# Go Review Checklist

Use this checklist to find incorrect or half-baked implementations, or not-matching my personal preference.

## General Problem

- Do long-blocking functions take `ctx context.Context` as the first argument? If not, add one.
- Is your file kept small? Keep it under 300 LoC.
  - If a struct type of many methods is defined in a single file and getting longer, then split file to a Exported method per a file.
  - Put unexported methods to file where more corresponding exported methods
  - If splitting files makes no sense, e.g. when there's no semantic / meaning break point in the source file, keep it long.

## Concurrent Constructs

Use:

- golang.org/x/sync/errgroup for multiple simultaneous works
- golang.org/x/sync/semaphore for (weighted) semaphore
- golang.org/x/sync/singleflight for a duplicate function call suppression mechanism
- golang.org/x/time/rate for a rate limiter

Rules:

- Do not wire `sync.WaitGroup` and `chan struct{}` by yourself as long as errgroup, semaphore and/or singleflight cover(s) the usecase.

## Types

- Do not use an anonymous struct type as a field type in a struct definition. Declare a named type instead.
  - Anonymous field types cannot be referenced by callers, have no methods, and force the full literal into every composite literal and test.

## JSON

- Does the code reject unknown fields with v1 `DisallowUnknownFields` or v2 `RejectUnknownMembers`? Remove it unless the project explicitly requires it.
  - Capture unknown fields with a v2 embedded fallback field instead: `` Unknown map[string]any `json:",embed"` ``.
  - Add a `Validate` method that rejects or warns on a non-empty `Unknown`.
  - Warn by default. Reject only when the project requires strictness.

## Text Width

Use:

- github.com/mattn/go-runewidth for the length of text on the display

Rules:

- Does the code align, pad, truncate or wrap text shown on a terminal by `len(s)` or `utf8.RuneCountInString(s)`? Use go-runewidth instead.
  - `len` counts bytes and `utf8.RuneCountInString` counts runes. Neither is the number of terminal cells: an East Asian wide character takes 2 cells and a combining character takes 0.
  - Measure with `runewidth.StringWidth`, cut with `runewidth.Truncate`, pad with `runewidth.FillLeft` / `runewidth.FillRight`, wrap with `runewidth.Wrap`.
- Do not use `fmt` width verbs such as `%-10s` to align text that may hold non-ASCII characters. They pad by rune count.

## Preference

- Opposing to `Go Review Comments`, do not use ALL-UPPERCASE for abbreviations in identifiers. Write `Id`, `Json`, `Http`, not `ID`, `JSON`, `HTTP`.
