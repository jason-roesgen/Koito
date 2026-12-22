#!/bin/bash
# Called by validate.sh with a fresh private build directory.
set -euo pipefail
out=$1
sha=2e0761fe1894f2a99e48ec0629f97bd5e48c2bb9
ops=ops/koito-test-pi/restore
[[ $(git --no-replace-objects rev-parse "$sha^{tree}") == 0c9bbf4652669a7ebee0b87f244ccbbd1c571316 ]]
mkdir -m 700 "$out"/{build,bundle}
git --no-replace-objects archive "$sha" go.mod go.sum cmd db engine imagecache internal queue assets ops/koito-desktop-test | tar -xf - -C "$out/build"
cp "$ops/fixture.go.in" "$out/build/internal/db/sqlite/physical_fixture_test.go"
cd "$out/build"
export GOPROXY=off GOWORK=off GOTOOLCHAIN=local GOFLAGS='' GOENV=off
if [[ ! -w $(go env GOCACHE) ]]; then export GOCACHE="$out/cache"; fi
if [[ ! -f $(pkg-config --variable=includedir vips)/vips/vips7compat.h ]]; then
  mkdir -p compat/vips
  printf '%s\n' '#include <vips/vips.h>' 'static inline void im__print_all(void) { vips_object_print_all(); }' > compat/vips/vips7compat.h
  export CPATH="$PWD/compat"
fi
export FIXTURE_OUT="$out/bundle"
go test -mod=readonly -buildvcs=false ./internal/db/sqlite -count=1 -run '^TestPhysicalRestoreFixture$'
cp ops/koito-desktop-test/rehearse.py "$FIXTURE_OUT"
# The desktop comparison's unmodified session harness and frozen SQLite methods.
cp ops/koito-desktop-test/restore_snapshot.go .
for f in portable_export portable_restore portable_spotify_catalog; do
  sed 's/^package sqlite$/package main/' "internal/db/sqlite/$f.go" > "$f.go"
done
sed -n '/^func saveSpotifyReplayLink(/,/^}/p' internal/db/sqlite/spotify_batch.go >> portable_restore.go
if [[ $2 == --local ]]; then
  go build -mod=readonly -buildvcs=false -o "$FIXTURE_OUT/koito" ./cmd/api
else
  export GOOS=linux GOARCH=arm64 CGO_ENABLED=0
fi
go build -mod=readonly -buildvcs=false -trimpath -o "$FIXTURE_OUT/restore" restore_snapshot.go portable_export.go portable_restore.go portable_spotify_catalog.go
