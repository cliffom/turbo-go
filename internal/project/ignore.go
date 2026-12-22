package project

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/bmatcuk/doublestar/v4"
)

const (
	ignoreFile     = ".gitignore"
	maxIgnoreBytes = 1 << 20
)

// Preserve escaped backslashes and already escaped braces. Git has no
// brace expansion, even when a pattern contains commas.
var literalBraces = strings.NewReplacer(`\\`, `\\`, `\{`, `\{`, `\}`, `\}`, "{", `\{`, "}", `\}`)

type scanDir struct {
	path  string
	rules *ignoreRules
}

// Each queued directory shares its ancestors' rules, scoped to this scan.
type ignoreRules struct {
	parent   *ignoreRules
	base     string
	patterns []ignorePattern
}

type ignorePattern struct {
	glob                       string
	include, directory, rooted bool
}

func (d *scanDir) load(ctx context.Context, diskPath string) {
	path := diskPath + string(filepath.Separator) + ignoreFile
	if ctx.Err() != nil {
		return
	}
	// A concurrent replacement must not redirect us to a symlink or block on a FIFO.
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxIgnoreBytes {
		return
	}
	data, err := io.ReadAll(io.LimitReader(f, maxIgnoreBytes+1))
	if err != nil || len(data) > maxIgnoreBytes {
		return
	}
	rules := &ignoreRules{parent: d.rules, base: d.path}
	for line := range strings.SplitSeq(strings.TrimPrefix(string(data), "\uFEFF"), "\n") {
		if ctx.Err() != nil {
			return
		}
		line = strings.TrimSuffix(line, "\r")
		for strings.HasSuffix(line, " ") && !strings.HasSuffix(line, `\ `) {
			line = strings.TrimSuffix(line, " ")
		}
		if strings.HasPrefix(line, "#") {
			continue
		}
		glob, include := strings.CutPrefix(line, "!")
		glob, directory := strings.CutSuffix(glob, "/")
		rooted := strings.Contains(glob, "/")
		glob = strings.TrimPrefix(glob, "/")
		if glob == "" {
			continue
		}
		// Git treats braces literally and a trailing /** matches only descendants.
		glob = literalBraces.Replace(glob)
		if strings.HasSuffix(glob, "/**") {
			glob += "/*"
		}
		if doublestar.ValidatePattern(glob) {
			rules.patterns = append(rules.patterns, ignorePattern{glob, include, directory, rooted})
		}
	}
	if len(rules.patterns) > 0 {
		d.rules = rules
	}
}

func (d scanDir) excludes(ctx context.Context, name, path string, dir bool) bool {
	if strings.HasPrefix(name, ".") || dir && (name == "vendor" || name == "node_modules") {
		return true
	}
	for rules := d.rules; rules != nil; rules = rules.parent {
		rel := strings.TrimPrefix(strings.TrimPrefix(path, rules.base), "/")
		for i := len(rules.patterns) - 1; i >= 0; i-- {
			if ctx.Err() != nil {
				return true
			}
			p := rules.patterns[i]
			if p.directory && !dir {
				continue
			}
			target := name
			if p.rooted {
				target = rel
			}
			if doublestar.MatchUnvalidated(p.glob, target) {
				return !p.include
			}
		}
	}
	return false
}
