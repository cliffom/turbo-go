#!/bin/bash
# Drive the unpacked app through an isolated tmux terminal with no host Go tools.
set -euo pipefail
cd "$(dirname "$0")/.."
tmp=$(mktemp -d /tmp/tgo-test.XXXXXXXX)
terminal() { tmux -f /dev/null -S "$tmp/socket" "$@"; }
cleanup() { terminal kill-server 2>/dev/null || true; rm -rf "$tmp"; }
trap cleanup EXIT
tar -xzf dist/turbo-go-darwin-arm64.tar.gz -C "$tmp"
# Prevent Delve from migrating the real account's configuration.
mkdir "$tmp/config"
touch "$tmp/config/dlv"
keys() { terminal send-keys "$@"; }
expect() {
  local screen
  for ((i=0; i<${2:-50}; i++)); do
    if [[ -n "${3:-}" ]]; then
      screen=$(terminal capture-pane -p -S "$3" -E "$3")
    else
      screen=$(terminal capture-pane -p)
    fi
    if [[ "$screen" == *"$1"* ]]; then echo "PASS  $1"; return; fi
    if [[ "$screen" == *" Messages "* && "$1" != "undefined: fmtt" ]]; then break; fi
    sleep 0.1
  done
  echo "Missing $1"; echo "$screen"; exit 1
}
# Exercise the real server before the first save, then repeat on disk.
check_language() {
  keys Down Down Down Down Down Down Down Home Right Right Right Right t
  expect 'undefined: fmtt' 450
  expect '║     8│    fmtt.Println'
  keys C-k p
  expect ' Live Problems '
  expect 'undefined: fmtt'
  terminal capture-pane -p
  keys Down Enter
  expect '8:5'
  keys C-z Home Right Right Right Right Right Right C-q h
  expect ' Go Documentation ' 150
  expect 'Println('
  terminal capture-pane -p
  keys Escape
  sleep 0.15
  keys C-q g
  expect 'print.go [read only]' 150
  keys C-q p
  expect '8:10'
  keys C-q o
  expect 'print.go [read only]' 150
  keys Escape
  sleep 0.15
  keys Home Right Right Right Right DC DC DC DC DC DC DC DC .
  expect ' Complete ' 150
  expect 'Ctrl+P, ? Help'
  keys Down
  expect '›Appendf'
  keys C-p '?'
  expect 'func Appendf('
  expect 'Appendf formats according'
  terminal capture-pane -p
  keys Escape
  expect '›Appendf'
  keys a p p
  expect 'fmt.app('
  expect '›Append ' 150
  keys BSpace BSpace BSpace
  expect 'fmt.('
  expect 'Errorf  func' 150
  keys Escape
  expect 'Ctrl+B Build'
  keys C-k m
  expect '›Append ' 150
  # Reopen the list with both legacy and extended Ctrl+Space encodings.
  keys Escape
  expect 'Ctrl+B Build'
  keys C-Space
  expect '›Append ' 150
  keys Escape
  expect 'Ctrl+B Build'
  keys -l $'\033[32;5u'
  expect '›Append ' 150
  keys Escape
  expect 'Ctrl+B Build'
  keys -l $'\033[27;5;32~'
  expect '›Append ' 150
  keys P r i n t l
  expect '›Println' 150
  terminal capture-pane -p
  keys Enter
  expect 'fmt.Println("Hello, Turbo Go!", answer)'
  keys Home Right Right Right Right Right Right Right C-Space
  expect ' Complete ' 150
  keys Escape
  sleep 0.15
  keys Home Up Up Up Up Up Up Up Home
}

start_ide() {
  terminal new-session -d -x 80 -y 25 -c "$tmp" \
    "exec /usr/bin/env -i TERM=xterm-256color LANG=en_US.UTF-8 PATH=/usr/bin:/bin HOME=$tmp XDG_CONFIG_HOME=$tmp/config GOCACHE=$tmp/cache GOPATH=$tmp/gopath GOPROXY=off GOSUMDB=off ./turbo-go/tgo"
}
start_ide
expect 'NONAME.GO'
expect 'Ctrl+O Open' 50 23
expect '1│    ' 50 2
terminal capture-pane -p
# Feedback must yield to the normal controls without another keystroke.
keys F1 F10 F9 C-F8 M-d M-x
keys C-q '?'
expect 'Help • Ctrl+Q'
keys Escape
sleep 0.15
keys Escape
sleep 0.15
keys C-k z
expect 'Unknown Ctrl+K command' 50 24
expect 'Ctrl+B Build' 50 24
# Replay the control bytes and CSI-u sequences observed in Terminal.app and Kitty.
for encoding in legacy extended; do
  if [[ $encoding == legacy ]]; then
    q=$'\021' k=$'\013' p=$'\020'
  else
    q=$'\033[113;5u' k=$'\033[107;5u' p=$'\033[112;5u'
  fi
  keys -l "$q"
  expect 'Ctrl+Q, Q Exit'
  keys -l "$q"
  expect 'Ctrl+B Build'
  keys -l "$k"
  expect 'Ctrl+K, P Live Problems'
  keys -l "$k"
  expect 'Ctrl+B Build'
  keys -l "$k$p"
  expect ' Live Problems '
  keys Escape
  expect 'Ctrl+B Build'
  keys -l "$p"
  expect 'Enter Open' 50 24
  keys f
  expect '› New Project'
  keys h
  expect '› New Project'
  keys Escape
  expect 'Enter Open' 50 24
  keys Escape
  expect 'Ctrl+B Build'
  keys -l 'ß©'
  expect '1│ß© ' 50 2
  keys C-z
  expect '1│ß ' 50 2
  keys C-z
  expect '1│    ' 50 2
  keys -l 'x'
  keys -l "${q}q"
  expect 'Unsaved'
  keys Escape
  expect 'Ctrl+P Menu' 50 24
  expect '1│x ' 50 2
  keys C-z
  expect '1:1' 50 23
done
# Supply real unsaved source for line navigation and offline gopls checks.
terminal load-buffer "$PWD/internal/project/starter.txt"
terminal paste-buffer -p
expect 'answer += 2'
keys C-j
expect 'Go to Line'
keys 8 Enter
expect '8:1' 50 23
keys C-p s l
expect 'Go to Line'
keys 1 Enter
expect '1:1' 50 23
check_language
keys C-q q
expect 'Unsaved'
keys d
sleep 0.3
if terminal has-session 2>/dev/null; then echo 'Scratch exit failed'; exit 1; fi
start_ide
expect 'NONAME.GO'
keys C-p h h
expect 'Getting Started'
expect 'Run Ctrl+R'
keys Escape
sleep 0.15
keys C-p
expect 'Enter Open' 50 24
keys Enter
expect '› New Project'
keys Right
expect 'Nothing to undo'
keys Left Enter
expect 'new directory'
keys turbo-go Enter
expect 'file exists'
keys C-u
keys hello Enter
expect 'main.go'
check_language
keys C-r
expect 'Hello, Turbo Go! 42' 450
expect 'Program finished'
keys Escape
sleep 0.15
keys Down Down Down Down Down Down Down Home Right Right Right Right t C-b
expect 'undefined: fmtt'
keys Enter
expect '8:5'
keys C-z C-b
expect 'Build successful'
keys Up C-k t
expect '●'
keys C-r
expect 'answer = 40' 450
keys C-p o g
expect 'gopls ready' 150
expect 'answer = 40'
terminal capture-pane -p
keys C-p d
expect 'Step Over'
keys o
expect 'answer = 42'
keys C-r
expect 'Program finished'
expect 'Hello, Turbo Go! 42' 450
keys Escape
sleep 0.15
keys C-p f n world Enter
expect 'world/main.go'
expect ' 2/2 '
keys C-q Down Escape
expect 'Ctrl+P Menu'
expect 'hello/main.go'
expect ' 1/2 '
expect '●'
keys C-q Up Escape
expect 'Ctrl+P Menu'
expect 'world/main.go'
expect ' 2/2 '
keys C-p w t
expect '┐╔'
expect 'hello/main.go'
expect ' 1/2 '
terminal capture-pane -p
terminal resize-window -x 40 -y 14
expect 'Too small to tile'
terminal resize-window -x 132 -y 43
# Wait for the new bottom edge. The previous top row can survive a resize.
expect '╚══ 1:1 ' 50 41
terminal resize-window -x 80 -y 25
expect '╚══ 1:1 ' 50 23
keys C-p w a
expect 'world/main.go' 50 3
expect ' 2/2 ' 50 3
keys C-p w s
expect '76×21  [5,3]'
keys Left Tab Left
expect '75×21  [4,3]'
expect 'Esc Cancel'
keys Escape
sleep 0.15
keys C-p w s
expect '76×21  [5,3]'
keys Left Tab Up Enter
expect 'Ctrl+P Menu'
terminal capture-pane -p
keys C-q z
expect 'world/main.go' 50 1
expect ' 2/2 ' 50 1
keys C-q z
expect 'hello/main.go'
expect ' 1/2 '
keys C-p w s
expect '76×20  [4,3]'
keys Escape
sleep 0.15
keys C-q z
expect 'world/main.go' 50 1
expect ' 2/2 ' 50 1
keys Home / / x Enter C-p w
expect 'world/main.go *'
expect '2 open'
terminal capture-pane -p
keys 1
expect 'hello/main.go'
expect ' 1/2 '
keys Home / / y Enter
expect 'hello/main.go *'
keys C-p w o
expect 'Unsaved'
keys d
expect 'Unsaved • world/main.go'
keys Escape
sleep 0.15
expect 'hello/main.go *'
expect ' 1/2 '
keys C-p f l
expect 'All changes saved'
grep -qx '//x' "$tmp/world/main.go"
grep -qx '//y' "$tmp/hello/main.go"
keys C-p f n third Enter
expect 'third/main.go'
expect ' 3/3 '
keys C-p w t
expect 'third/main.go' 50 12
expect ' 3/3 ' 50 12
expect 'world/main.go' 50 1
expect ' 2/3 ' 50 1
expect 'hello/main.go' 50 1
expect ' 1/3 ' 50 1
terminal resize-window -x 132 -y 43
expect 'third/main.go' 50 21
expect ' 3/3 ' 50 21
keys C-p w a
expect 'third/main.go' 50 5
expect ' 3/3 ' 50 5
keys C-q Down Escape
expect 'Ctrl+P Menu'
expect 'hello/main.go' 50 1
expect ' 1/3 ' 50 1
terminal resize-window -x 80 -y 25
expect 'Ctrl+P Menu' 50 24
keys C-p w o
expect 'NONAME.GO'
expect '1│    ' 50 2
mkdir "$tmp/third/alpha 你好" "$tmp/third/beta"
cp "$tmp/third/main.go" "$tmp/third/alpha 你好/main.go"
cp "$tmp/third/main.go" "$tmp/third/beta/main.go"
keys C-o
expect 'Folders and files'
terminal set-buffer 'third/alpha 你好/main.go'
terminal paste-buffer -p
expect 'third/alpha 你好/main.go'
keys Enter
expect 'main.go' 50 1
keys C-o
expect 'alpha 你好' 50 5
keys BSpace
expect 'beta/'
terminal capture-pane -p
keys Enter
expect 'alpha 你好' 50 5
keys Escape
sleep 0.15
keys C-t mng
expect '1 / 3'
expect 'alpha 你好/main.go'
expect 'beta/main.go'
terminal capture-pane -p
keys Down Down Enter
expect 'beta/main.go' 50 1
expect ' 2/2 ' 50 1
keys C-p f q alphmgo Enter
expect 'alpha 你好/main.go' 50 1
expect ' 1/2 ' 50 1
keys C-e
expect 'Last opened'
expect 'Project'
terminal capture-pane -p
keys Down Enter
expect 'third/main.go' 50 1
expect ' 3/3 ' 50 1
keys C-q q
sleep 0.3
if terminal has-session 2>/dev/null; then echo 'Exit failed'; exit 1; fi

# Exercise the eight-color fallback without the optional language server.
mv "$tmp/turbo-go/gopls" "$tmp/turbo-go/gopls.disabled"
terminal new-session -d -x 80 -y 25 -c "$tmp" \
  "exec /usr/bin/env -i TERM=xterm LANG=en_US.UTF-8 PATH=/usr/bin:/bin HOME=$tmp XDG_CONFIG_HOME=$tmp/config ./turbo-go/tgo hello/main.go"
expect 'main.go'
expect 'gopls offline • Ctrl+P, O, G Restart'
terminal resize-window -x 40 -y 14
expect 'gopls offline Ctrl+P, O, G'
keys C-p h a
expect 'gopls           unavailable'
keys Escape
sleep 0.15
keys C-p h h / args
expect 'Run → Arguments'
keys C-u gutter
expect 'Options → Line Numbers'
keys C-u 'toggle breakpoint'
expect 'Debug → Toggle Breakpoint'
keys C-u 'find references'
expect 'Browse → Find References'
expect 'Ctrl+P, B, R'
expect 'gopls unavailable'
terminal capture-pane -p
keys C-u xyzzy
expect 'No matching commands'
keys Escape
sleep 0.15
expect 'Getting Started'
keys Escape
sleep 0.15
expect 'gopls offline Ctrl+P, O, G'
keys C-p o g
expect 'gopls offline Ctrl+P, O, G'
terminal capture-pane -p
terminal resize-window -x 80 -y 25
expect 'gopls offline • Ctrl+P, O, G Restart'
keys C-p f r
expect 'third/main.go'
expect 'alpha 你好/main.go'
keys Escape
sleep 0.15
keys Down Down Down Down Down Down C-p d b
expect '●'
keys C-p w
expect '✓'
expect '›'
keys C-p
sleep 0.15
keys C-q q
sleep 0.3
if terminal has-session 2>/dev/null; then echo 'Limited-color exit failed'; exit 1; fi
