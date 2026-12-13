#!/bin/bash
# Install the same verified server in the development and distribution bins.
set -eu
version=v0.25.0
sum=h1:BF5h3/yaq+++w+mMRlp1Iggdt7sgCRrCIXoWAcgises=
module=golang.org/x/tools/gopls
export GOBIN="$1"
verify() {
  go version -m "$GOBIN/gopls" | awk -v path="$module" -v v="$version" -v hash="$sum" '
    $1=="mod" && $2==path && $3==v && $4==hash { found=1 }
    END { exit !found }'
}
if [[ ! -x "$GOBIN/gopls" ]] || ! verify; then
  go install -trimpath "$module@$version"
  verify
fi
