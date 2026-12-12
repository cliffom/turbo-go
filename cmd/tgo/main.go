// Command tgo opens a Go source file or module in the terminal IDE.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/ide"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "tgo:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	const usage = "usage: tgo [--clean] [directory | file.go]\n  --clean  Start without the saved layout or target"
	clean := len(args) > 0 && args[0] == "--clean"
	if clean {
		args = args[1:]
	}
	if len(args) > 1 {
		return errors.New(usage)
	}
	var path string
	if len(args) == 1 {
		path = args[0]
		if path == "--help" || path == "-h" {
			fmt.Println(usage)
			return nil
		}
	}
	if err := configureTools(); err != nil {
		return fmt.Errorf("configure toolchain: %w", err)
	}
	s, err := tcell.NewScreen()
	if err != nil {
		return fmt.Errorf("create screen: %w", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	return ide.Run(ctx, s, path, clean)
}

// Use the distribution's SDK and sibling Delve only in this process tree.
func configureTools() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	bin := filepath.Dir(exe)
	root := filepath.Join(bin, "go")
	var paths []string
	if _, err := os.Stat(filepath.Join(bin, "dlv")); err == nil {
		paths = append(paths, bin)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if _, err := os.Stat(filepath.Join(root, "bin", "go")); err == nil {
		if err := os.Setenv("GOROOT", root); err != nil {
			return err
		}
		if err := os.Setenv("GOTOOLCHAIN", "local"); err != nil {
			return err
		}
		paths = append(paths, filepath.Join(root, "bin"))
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if len(paths) == 0 {
		return nil
	}
	paths = append(paths, filepath.SplitList(os.Getenv("PATH"))...)
	return os.Setenv("PATH", strings.Join(paths, string(os.PathListSeparator)))
}
