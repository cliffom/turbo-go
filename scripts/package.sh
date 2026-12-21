#!/bin/bash
# Build a relocatable macOS arm64 archive. No writes to the global Go installation.
set -euo pipefail
cd "$(dirname "$0")/.."
[[ "$(uname -sm)" == "Darwin arm64" ]] || { echo "Requires macOS arm64"; exit 1; }
sdk=go1.27.5.darwin-arm64.tar.gz
sha=fc3e42ad253316ca380b8c79650e5949a2070035240bcba14020400eef19d2b0
mkdir -p .cache dist
if [[ ! -f .cache/go.tar.gz ]]; then
  curl -fLsS "https://go.dev/dl/$sdk" -o .cache/go.tar.gz.part
  mv .cache/go.tar.gz.part .cache/go.tar.gz
fi
echo "$sha  .cache/go.tar.gz" | shasum -a 256 -c -
stage=$(mktemp -d "$PWD/dist/.build.XXXXXXXX")
trap 'rm -rf "$stage"' EXIT
app="$stage/turbo-go"
mkdir -p "$app/licenses"
# Omit Go's own tests and API history. Keep the standard library sources
# and the commands that go tool builds on demand, including nm and pprof.
tar -xzf .cache/go.tar.gz -C "$app" \
  --exclude=go/test --exclude=go/api \
  --exclude='go/src/*_test.go' --exclude=go/src/testdata --exclude='go/src/*/testdata' \
  --exclude=go/src/cmd/{asm,cgo,compile,cover,fix,go,gofmt,link,preprofile,vet}
export GOROOT="$app/go" GOTOOLCHAIN=local
export PATH="$GOROOT/bin:$PATH"
python3 scripts/graphics.py "$app" --licenses "$app/licenses"
go build -trimpath -o "$app/tgo" ./cmd/tgo
GOBIN="$app" go install -trimpath github.com/go-delve/delve/cmd/dlv@v1.27.2
go version -m "$app/dlv" | grep -F 'h1:dhcjFjiVoQI53uwsG7EqYiMhdvFuywsBZx4KDOK+sYE=' >/dev/null
bash scripts/gopls.sh "$app"
go mod verify
# Include notices for the modules actually linked into the executables.
cache=$(go env GOMODCACHE)
# Relative binary names keep the local staging path out of the manifest.
(cd "$stage" && go version -m turbo-go/tgo turbo-go/dlv turbo-go/gopls) > "$app/versions.txt"
# Git builds can stamp a local module with a pseudo-version. It lives in
# this checkout, while Delve and all external dependencies use the cache.
awk -v localmod="$(go list -m)" '($1=="dep" || $1=="mod") && $2!=localmod && $3 ~ /^v/ {print $2 "@" $3}' "$app/versions.txt" | sort -u |
while read -r module; do
  target="$app/licenses/$module"
  mkdir -p "$target"
  # The Go module cache escapes uppercase letters as ! plus lowercase.
  escaped=$(printf '%s' "$module" | LC_ALL=C sed -E 's/([A-Z])/!\1/g' | LC_ALL=C tr 'A-Z' 'a-z')
  for file in "$cache/$escaped"/{LICENSE*,COPYING*,NOTICE*,PATENTS*}; do
    if [[ -f "$file" ]]; then cp "$file" "$target/"; fi
  done
  [[ -n "$(ls -A "$target")" ]] || { echo "Missing license for $module"; exit 1; }
done
python3 scripts/package_docs.py "$app"
COPYFILE_DISABLE=1 tar -czf "$stage/turbo-go-darwin-arm64.tar.gz" -C "$stage" turbo-go
mv "$stage/turbo-go-darwin-arm64.tar.gz" dist/
(cd dist && shasum -a 256 turbo-go-darwin-arm64.tar.gz > SHA256SUMS)
