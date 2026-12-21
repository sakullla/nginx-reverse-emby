#!/bin/sh
# Build standalone native nre-control-plane binaries with embedded frontend,
# join-agent scripts, and official-market.lock.
# Usage: sh scripts/build-panel-assets.sh <out_dir> <ldflags> [frontend_dist_dir]
set -eu

if [ "$#" -lt 2 ]; then
    echo "Usage: $0 <out_dir> <ldflags> [frontend_dist_dir]" >&2
    exit 2
fi

out_dir=$1
ldflags=$2
repo_root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
frontend_dist_dir=${3:-"$repo_root/panel/frontend/dist"}
platforms=${PANEL_PLATFORMS:-"windows-amd64 windows-arm64"}

embed_root="$repo_root/panel/backend-go/internal/controlplane/embeddedassets"
embed_frontend="$embed_root/frontend"
embed_scripts="$embed_root/scripts"

if [ ! -f "$frontend_dist_dir/index.html" ]; then
    echo "Frontend build output missing index.html: $frontend_dist_dir" >&2
    exit 1
fi
if [ ! -f "$repo_root/scripts/join-agent.sh" ] || [ ! -f "$repo_root/scripts/join-agent.ps1" ]; then
    echo "Join-agent scripts missing under $repo_root/scripts" >&2
    exit 1
fi
if [ ! -f "$repo_root/official-market.lock" ]; then
    echo "official-market.lock missing at $repo_root/official-market.lock" >&2
    exit 1
fi

cleanup() {
    rm -rf "$embed_frontend" "$embed_scripts"
    mkdir -p "$embed_frontend" "$embed_scripts"
    : > "$embed_frontend/.gitkeep"
    : > "$embed_scripts/.gitkeep"
}
trap cleanup EXIT INT TERM

mkdir -p "$out_dir"
out_dir=$(CDPATH= cd -- "$out_dir" && pwd)

rm -rf "$embed_frontend" "$embed_scripts"
mkdir -p "$embed_frontend" "$embed_scripts"
cp -R "$frontend_dist_dir"/. "$embed_frontend"/
cp "$repo_root/scripts/join-agent.sh" "$embed_scripts/join-agent.sh"
cp "$repo_root/scripts/join-agent.ps1" "$embed_scripts/join-agent.ps1"
tr -d '\r' < "$embed_scripts/join-agent.sh" > "$embed_scripts/join-agent.sh.tmp"
mv "$embed_scripts/join-agent.sh.tmp" "$embed_scripts/join-agent.sh"
cp "$repo_root/official-market.lock" "$embed_root/official-market.lock"

cd "$repo_root/panel/backend-go"

for platform in $platforms; do
    os=${platform%-*}
    arch=${platform#*-}
    filename="nre-control-plane-$platform"
    if [ "$os" = "windows" ]; then
        filename="$filename.exe"
    fi
    binary="$out_dir/$filename"
    echo "Building $filename"
    CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -ldflags "$ldflags" -o "$binary" ./cmd/nre-control-plane
    digest=$(sha256sum "$binary")
    size=$(wc -c < "$binary" | tr -d '[:space:]')
    printf '{"schema_version":1,"filename":"%s","platform":"%s","sha256":"%s","size":%s}\n' \
        "$filename" "$platform" "${digest%% *}" "$size" > "$binary.manifest.json"
done
