#!/usr/bin/env bash

set -e

# Verbatim helper packages, by name. Each lives at
# helpers/internal/zzscaffolding/<name>/ and is mirrored under <module-root>,
# so helpers/internal/zzscaffolding/cobralogger/ lands at
# <module-root>/internal/zzscaffolding/cobralogger/. Every *.go file in the
# package (source and _test.go alike) is copied. The README of
# internal/zzscaffolding/ is copied on every run, whatever the selection.
#
# The default set fits a single-module cobra project. --only exists because
# cobralogger imports github.com/spf13/cobra: a std-interface module or the
# library module of a multi-module repository must not pull it in. A std
# module takes stdlogger instead, which uses the standard flag package.
DEFAULT_PKGS=(libver cobralogger userdir versioninfo cmdsignals)
KNOWN_PKGS=(cmdsignals cobralogger libver stdlogger userdir versioninfo)
# cmdsignals is special-cased: signals.go (the project-owned ExitSignals set,
# which may evolve per project) is copied whenever cmdsignals is selected; the
# rest of the package (the NotifyContext wiring and its tests, a thin wrapper
# over github.com/ngicks/go-common/atomicsignal) is copied only with
# --cmdsignals-full.

SCRIPT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
HELPERS_DIR="$SCRIPT_DIR/helpers"

usage() {
  echo "Usage:"
  echo "  $0 <module-root> [--only <pkg>[,<pkg>...]] [--cmdsignals-full]"
  echo ""
  echo "Copies the verbatim helper packages (source and tests) and a README"
  echo "into <module-root>/internal/zzscaffolding/, mirroring each package's path."
  echo "<module-root> is the directory holding the target go.mod. In a"
  echo "multi-module repository, run the script once per module that needs"
  echo "helpers: Go's internal/ rule stops at module boundaries."
  echo ""
  echo "Default selection (no --only), under internal/zzscaffolding/:"
  echo ""
  echo "  libver/                  source of the module version"
  echo "  cobralogger/             --log-format / --log-level (imports cobra)"
  echo "  userdir/                 data / state / runtime base dirs"
  echo "  versioninfo/             Version + build info, text / JSON output"
  echo "  cmdsignals/signals.go    the ExitSignals set only"
  echo ""
  echo "Options:"
  echo ""
  echo "  --only <pkgs>       copy only the listed packages, comma-separated:"
  echo "                      ${KNOWN_PKGS[*]}"
  echo "                      a std module takes stdlogger, never cobralogger"
  echo "  --cmdsignals-full   also copy the rest of cmdsignals (NotifyContext"
  echo "                      and tests); depends on"
  echo "                      github.com/ngicks/go-common/atomicsignal"
  echo ""
  echo "A re-run overwrites every copied file except libver/libver.go and"
  echo "cmdsignals/signals.go, which hold project values and are kept when"
  echo "they already exist."
  echo ""
  echo "<module-root> must already exist."
  exit 1
}

# These files hold project values: the module version and the ExitSignals
# set. A re-run must not reset them, so an existing copy is kept.
PROJECT_OWNED=(libver/libver.go cmdsignals/signals.go)

# copy_file <src> <rel>: copies src to $DEST/<rel>.
copy_file() {
  local src="$1"
  local rel="$2"
  local owned
  for owned in "${PROJECT_OWNED[@]}"; do
    if [[ "$rel" == "internal/zzscaffolding/$owned" && -e "$DEST/$rel" ]]; then
      echo "  $rel (kept: project-owned)"
      return 0
    fi
  done
  cp "$src" "$DEST/$rel"
  echo "  $rel"
}

copy_dir() {
  local rel="internal/zzscaffolding/$1"
  local src_dir="$HELPERS_DIR/$rel"
  local dst_dir="$DEST/$rel"

  if [[ ! -d "$src_dir" ]]; then
    echo "Error: helper source not found: $src_dir" >&2
    exit 1
  fi

  mkdir -p "$dst_dir"
  local f
  for f in "$src_dir"/*.go; do
    [[ -e "$f" ]] || continue
    copy_file "$f" "$rel/$(basename "$f")"
  done
}

copy_cmdsignals_signals_only() {
  local rel="internal/zzscaffolding/cmdsignals"
  local src="$HELPERS_DIR/$rel/signals.go"
  local dst_dir="$DEST/$rel"

  if [[ ! -f "$src" ]]; then
    echo "Error: helper source not found: $src" >&2
    exit 1
  fi

  mkdir -p "$dst_dir"
  copy_file "$src" "$rel/signals.go"
}

copy_readme() {
  local rel="internal/zzscaffolding/README.md"

  mkdir -p "$DEST/internal/zzscaffolding"
  cp "$HELPERS_DIR/$rel" "$DEST/$rel"
  echo "  $rel"
}

is_known() {
  local p
  for p in "${KNOWN_PKGS[@]}"; do
    [[ "$p" == "$1" ]] && return 0
  done
  return 1
}

DEST=""
ONLY=""
WITH_CMDSIGNALS_FULL=0
while [[ $# -gt 0 ]]; do
  case "$1" in
    --cmdsignals-full) WITH_CMDSIGNALS_FULL=1; shift ;;
    --only)
      [[ $# -ge 2 ]] || { echo "Error: --only needs a value" >&2; usage; }
      ONLY="$2"; shift 2 ;;
    --only=*) ONLY="${1#--only=}"; shift ;;
    -h|--help) usage ;;
    -*) echo "Error: unknown option: $1" >&2; usage ;;
    *)
      if [[ -n "$DEST" ]]; then
        echo "Error: unexpected argument: $1" >&2
        usage
      fi
      DEST="$1"; shift ;;
  esac
done

if [[ -z "$DEST" ]]; then
  echo "Error: provide a module root" >&2
  usage
fi
if [[ ! -d "$DEST" ]]; then
  echo "Error: module root does not exist: $DEST" >&2
  exit 1
fi

if [[ -n "$ONLY" ]]; then
  IFS=',' read -r -a PKGS <<< "$ONLY"
else
  PKGS=("${DEFAULT_PKGS[@]}")
fi

for p in "${PKGS[@]}"; do
  if ! is_known "$p"; then
    echo "Error: unknown helper package: $p" >&2
    usage
  fi
done

echo "Copying helpers into $DEST"
copy_readme
for p in "${PKGS[@]}"; do
  if [[ "$p" == cmdsignals ]]; then
    if [[ "$WITH_CMDSIGNALS_FULL" -eq 1 ]]; then
      copy_dir cmdsignals
    else
      copy_cmdsignals_signals_only
    fi
  else
    copy_dir "$p"
  fi
done
