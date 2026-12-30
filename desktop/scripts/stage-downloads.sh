#!/bin/sh
set -eu

source_dir=${1:-desktop/dist}
target=frontend/public/desktop-builds
mkdir -p "$target"
staging=$(mktemp -d "$target/.stage.XXXXXX")
trap 'rm -rf "$staging"' EXIT
manifest="$staging/manifest.json"
printf '[' > "$manifest"
separator=''
for file in Serpentmaster-macos-universal.zip Serpentmaster.exe Serpentmaster-linux-amd64.zip; do
    if [ ! -s "$source_dir/$file" ]; then
        echo "Missing desktop package: $source_dir/$file" >&2
        exit 1
    fi
    cp "$source_dir/$file" "$staging/$file"
    printf '%s"%s"' "$separator" "$file" >> "$manifest"
    separator=','
done
printf ']\n' >> "$manifest"
for package in "$staging"/*; do
    if [ "$package" != "$manifest" ]; then
        mv "$package" "$target/"
    fi
done
mv "$manifest" "$target/manifest.json"
