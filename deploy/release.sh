#!/usr/bin/env bash
# Server uchun arxiv yig'adi: bin/, data/, analytics/, web/ va deploy/.
#   deploy/release.sh [arxiv yo'li]
set -euo pipefail
cd "$(dirname "$0")/.."
version="$(git describe --tags --always --dirty)"
out="${1:-var/index-$version.tar.gz}"
stage="$(mktemp -d)"

CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$stage/bin/indexd" ./core/cmd/indexd
(cd web && INDEX_API_URL=http://127.0.0.1:8180 npm run build)
mkdir -p "$stage/web/.next" "$stage/analytics"
cp -r web/.next/standalone/. "$stage/web/"
cp -r web/.next/static "$stage/web/.next/static"
if [ -d web/public ]; then cp -r web/public "$stage/web/public"; fi
cp -r data deploy "$stage/"
cp -r analytics/index_analytics analytics/pyproject.toml "$stage/analytics/"
echo "$version" > "$stage/VERSION"
tar -C "$stage" --exclude=__pycache__ --owner=0 --group=0 -czf "$out" .
echo "$out"
