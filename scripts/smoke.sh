#!/bin/bash
# Drive the unpacked app through an isolated tmux terminal with no host Go tools.
set -euo pipefail
cd "$(dirname "$0")/.."
tmp=$(mktemp -d /tmp/tgo-test.XXXXXXXX)
terminal() { tmux -f /dev/null -S "$tmp/socket" "$@"; }
cleanup() { terminal kill-server 2>/dev/null || true; rm -rf "$tmp"; }
trap cleanup EXIT
tar -xzf dist/turbo-go-darwin-arm64.tar.gz -C "$tmp"
terminal new-session -d -x 80 -y 25 -c "$tmp" \
  "exec /usr/bin/env -i TERM=xterm-256color LANG=en_US.UTF-8 PATH=/usr/bin:/bin HOME=$tmp GOCACHE=$tmp/cache GOPATH=$tmp/gopath GOPROXY=off GOSUMDB=off ./turbo-go/tgo"
keys() { terminal send-keys "$@"; }
expect() {
  local screen
  for ((i=0; i<${2:-50}; i++)); do
    screen=$(terminal capture-pane -p)
    if [[ "$screen" == *"$1"* ]]; then echo "PASS  $1"; return; fi
    if [[ "$screen" == *" Messages "* && "$1" != "undefined: fmtt" ]]; then break; fi
    sleep 0.1
  done
  echo "Missing $1"; echo "$screen"; exit 1
}
expect 'NONAME.GO'
keys F1
expect 'Ctrl+P opens the menus'
expect 'Ctrl+F9  /  Ctrl+R'
keys Escape
sleep 0.15
keys C-p
expect 'New Program'
keys Right
expect 'Nothing to undo'
keys Left Enter
expect 'new directory'
keys turbo-go Enter
expect 'file exists'
keys C-u
keys hello Enter
expect 'main.go'
keys C-F9
expect 'Hello, Turbo Go! 42' 450
expect 'Program finished'
keys Escape
sleep 0.15
keys Down Down Down Down Down Down Down Home Right Right Right Right t F9
expect 'undefined: fmtt'
keys Enter
expect '8:5'
keys C-z F9
expect 'Build successful'
keys Up C-F8
expect '●'
keys C-F9
expect 'answer = 40' 450
terminal capture-pane -p
keys M-d
expect 'Step Over'
keys o
expect 'answer = 42'
keys C-F9
expect 'Program finished'
expect 'Hello, Turbo Go! 42' 450
keys M-x
sleep 0.3
if terminal has-session 2>/dev/null; then echo 'Exit failed'; exit 1; fi
