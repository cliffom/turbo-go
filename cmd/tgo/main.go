// Command tgo opens a Go source file or module in the terminal IDE.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/ide"
	"github.com/cliffom/turbo-go/internal/project"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "tgo:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("tgo", flag.ContinueOnError)
	clean := flags.Bool("clean", false, "Start without the saved layout or target")
	noMouse := flags.Bool("no-mouse", false, "Leave the mouse to the terminal for text selection")
	var version bool
	flags.BoolVar(&version, "version", false, "Print the Turbo Go version and exit")
	flags.BoolVar(&version, "v", false, "Alias for --version")
	flags.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: tgo --version | -v\n       tgo [--clean] [--no-mouse] [directory | file.go]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if version {
		_, err := fmt.Fprintln(stdout, "Turbo Go", project.IDEVersion())
		return err
	}
	if flags.NArg() > 1 {
		flags.Usage()
		return errors.New("expected at most one launch path")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	bin := filepath.Dir(exe)
	if err := configureTools(bin); err != nil {
		return fmt.Errorf("configure toolchain: %w", err)
	}
	s, err := tcell.NewScreen()
	if err != nil {
		return fmt.Errorf("create screen: %w", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	// Never substitute a global language server for a missing bundled tool.
	return ide.Run(ctx, s, flags.Arg(0), *clean, *noMouse, bin)
}

// Use the distribution's SDK and sibling Delve only in this process tree.
func configureTools(bin string) error {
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
