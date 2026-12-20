#!/bin/sh
# Run from go-agent/ in the Linux image builder or release job.
set -eu
out_dir=$1
ldflags=$2
format=${3:-raw}
case "$format" in
    raw|gzip) ;;
    *) echo "Expected raw or gzip" >&2; exit 2 ;;
esac
mkdir -p "$out_dir"
for os in linux darwin windows; do
    for arch in amd64 arm64; do
        platform="$os-$arch"
        filename="nre-agent-$platform"
        if [ "$os" = windows ]; then filename="$filename.exe"; fi
        binary="$out_dir/$filename"
        echo "Building $filename"
        CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -ldflags "$ldflags" -o "$binary" ./cmd/nre-agent
        digest=$(sha256sum "$binary")
        size=$(stat -c %s "$binary")
        printf '{"schema_version":1,"filename":"%s","platform":"%s","sha256":"%s","size":%s}\n' \
            "$filename" "$platform" "${digest%% *}" "$size" > "$binary.manifest.json"
        if [ "$format" = gzip ]; then
            gzip -9nf "$binary"
            chmod 644 "$binary.gz"
        fi
    done
done
