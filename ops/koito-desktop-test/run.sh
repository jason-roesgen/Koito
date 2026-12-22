#!/usr/bin/env bash
set -euo pipefail
umask 077
ulimit -c 0
cd -- "$(dirname -- "$0")/../.."
source_id=537492093811271a726e665f29cf93ae951087a5
restore_id=86dac168a7c0866b403b32d638908cb7011d15ab
case "${1:-}" in
  rehearse|prepare|inspect|sanitize|review|ingest|preserve|verify-preservation|reconcile|restore-rehearsal|compare-restore|staging) ;;
  *) echo "Usage: $0 rehearse|prepare|inspect|sanitize|review|ingest|preserve|verify-preservation|reconcile|restore-rehearsal|compare-restore|staging" >&2; exit 2 ;;
esac
[[ $# == 1 ]]
if [[ $1 == review ]]; then
  echo "Building the pinned native review API offline. Allow a few minutes for a cold build."
fi
root=$(mktemp -d /tmp/koito-phase64.XXXXXXXX)
trap 'rm -rf -- "$root"' EXIT
export GOPROXY=off GOWORK=off GOTOOLCHAIN=local GOFLAGS='' GOENV=off
if [[ ! -w $(go env GOCACHE) ]]; then export GOCACHE="$root/go-cache"; fi
build_id=$source_id
restore=false
if [[ $1 == restore-rehearsal || $1 == compare-restore ]]; then build_id=$restore_id; restore=true; fi
if [[ $1 == staging ]]; then
  build_id=2e0761fe1894f2a99e48ec0629f97bd5e48c2bb9
  [[ $(git --no-replace-objects rev-parse "$build_id^{tree}") == 0c9bbf4652669a7ebee0b87f244ccbbd1c571316 ]]
  restore=true
  cp ops/koito-desktop-test/{stage_combined,snapshot_prod}.py ops/koito-test-pi/{staging_inspect,staging_rehearsal}.py "$root/"
fi
git --no-replace-objects archive "$build_id" go.mod go.sum cmd db engine imagecache internal queue assets |
  tar -x -C "$root"
cp ops/koito-desktop-test/{inspect.go,inspect_test.go,rehearse.py,review.py,sanitize_spotify.py,diagnose.py,ingest.py,preserve.py,export_snapshot.go,reconcile.py,reconcile_snapshot.go,snapshot_source.py,restore_snapshot.go,restore_rehearsal.py,assess_catalog.py,compare_restore.py} "$root/"
cd "$root"
if [[ $1 == preserve || $1 == verify-preservation || $1 == reconcile || $restore == true ]]; then
  printf '%s\n' "$source_id" > SOURCE
  if [[ $1 != verify-preservation ]]; then
    sed 's/^package sqlite$/package main/' internal/db/sqlite/portable_export.go > export_projection.go
    if [[ $1 == reconcile || $restore == true ]]; then
      echo "Building the pinned offline migration and comparison tools…"
      go build -mod=readonly -buildvcs=false -o reconcile-snapshot reconcile_snapshot.go export_projection.go
      if [[ $restore == true ]]; then
        printf '%s\n' "$build_id" > RESTORE_SOURCE
        # Use the pinned restore implementation including its replay-link writer.
        sed 's/^package sqlite$/package main/' internal/db/sqlite/portable_restore.go > restore_projection.go
        sed -n '/^func saveSpotifyReplayLink(/,/^}/p' internal/db/sqlite/spotify_batch.go >> restore_projection.go
        sed 's/^package sqlite$/package main/' internal/db/sqlite/portable_spotify_catalog.go > spotify_catalog.go
        go build -mod=readonly -buildvcs=false -o restore-snapshot restore_snapshot.go export_projection.go restore_projection.go spotify_catalog.go
        if [[ $1 == staging ]]; then
          python3 -I -S -B -u stage_combined.py
          exit
        fi
        if [[ $1 == compare-restore ]]; then
          python3 -I -S -B -u compare_restore.py
          exit
        fi
        python3 -I -S -B -u restore_rehearsal.py
        exit
      fi
      python3 -I -S -B -u reconcile.py
      exit
    fi
    go build -mod=readonly -buildvcs=false -o export-snapshot export_snapshot.go export_projection.go
  fi
  python3 -I -S -B -u preserve.py "$1"
  exit
fi
if [[ $1 != review && $1 != ingest ]]; then
  go build -mod=readonly -buildvcs=false -o inspect inspect.go
fi
if [[ $1 == inspect || $1 == sanitize ]]; then
  # Keep local paths out of process arguments and shell history.
  read -r -s -p 'Absolute path to your own Extended Streaming History audio JSON or ZIP: ' input
  echo >&2
  printf '%s\n' "$input" | ./inspect "$1"
  exit
fi
# Arch libvips 8.19 dropped the legacy debug entry point used by bimg v1.1.9.
if [[ ! -f $(pkg-config --variable=includedir vips)/vips/vips7compat.h ]]; then
  mkdir -p compat/vips
  printf "%s\n" "#include <vips/vips.h>" "static inline void im__print_all(void) { vips_object_print_all(); }" > compat/vips/vips7compat.h
  export CPATH="$root/compat"
fi
go build -mod=readonly -buildvcs=false -ldflags "-X main.Version=desktop-test-$source_id" -o koito ./cmd/api
printf '%s\n' "$source_id" > SOURCE
if [[ $1 == ingest ]]; then
  python3 -I -S -B -u ingest.py execute
  exit
fi
if [[ $1 == review ]]; then
  python3 -I -S -B -u review.py
  exit
fi
go test -mod=readonly inspect.go inspect_test.go
if [[ $1 == prepare ]]; then
  python3 -I -B rehearse.py --prepare
  trap - EXIT
  printf 'Private temporary API build in %s\n' "$root"
else
  python3 -I -B rehearse.py
fi
