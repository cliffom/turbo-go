package project

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// GoCommand is the runner's cancellable SDK invocation. Project owns the
// queries and metadata, without depending on the process or debugger packages.
type GoCommand func(ctx context.Context, dir string, env []string, args ...string) ([]byte, error)

// Target identifies a command independently of any source window. Root is
// the base for display paths, even for workspace members outside that tree.
type Target struct {
	Dir, Root, Work, Mod, ModulePath string
}

// NewProgramTarget selects a freshly created standalone module even when
// its parent has a go.work that does not include the new directory.
func NewProgramTarget(file string) Target {
	dir := filepath.Dir(file)
	return Target{Dir: dir, Root: dir, Mod: filepath.Join(dir, "go.mod"), ModulePath: starterModule}
}

// Label returns the package path relative to the workspace or module.
func (t Target) Label() string {
	rel, err := filepath.Rel(t.Root, t.Dir)
	if err != nil {
		return t.Dir
	}
	if rel == "." {
		return ". (" + filepath.Base(t.Dir) + ")"
	}
	if filepath.IsLocal(rel) {
		return "./" + filepath.ToSlash(rel)
	}
	return filepath.ToSlash(rel)
}

// Env keeps a workspace in effect even in an external member directory.
// A standalone package has no module and builds in GOPATH mode.
func (t Target) Env() []string {
	if t.Work != "" {
		return []string{"GOWORK=" + t.Work}
	}
	if t.Mod == "" {
		return []string{"GO111MODULE=off", "GOWORK=off"}
	}
	return []string{"GOWORK=off"}
}

type module struct {
	Dir, GoMod, Path string
}

type goPackage struct {
	Name, Dir               string
	physical                string            // Resolved directory for matching open documents.
	links                   map[string]string // Source filename to resolved symlink destination.
	GoFiles, CgoFiles       []string
	CFiles, CXXFiles        []string
	MFiles, HFiles          []string
	FFiles, SFiles          []string
	SwigFiles, SwigCXXFiles []string
	SysoFiles, EmbedFiles   []string
	Module                  *module
	DepOnly                 bool
	Error                   *struct{ Err string }
}

// Go emits consecutive JSON objects, one per package or main module.
func decodeList[T any](ctx context.Context, data []byte) ([]T, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	var result []T
	for dec.More() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var v T
		if err := dec.Decode(&v); err != nil {
			return nil, fmt.Errorf("reading go list: %w", err)
		}
		result = append(result, v)
	}
	return result, ctx.Err()
}

// ErrNoCommand means discovery succeeded but found no runnable package.
var ErrNoCommand = errors.New("no main package found")

// WorkspaceScope keeps session identity and the initial command scan on
// the same Go environment, without a second go env or workspace query.
type WorkspaceScope struct {
	base     Target
	patterns []string
}

// ResolveWorkspace finds the Go workspace, standalone module or folder for path.
func ResolveWorkspace(ctx context.Context, path string, run GoCommand) (WorkspaceScope, error) {
	base, patterns, err := scope(ctx, path, run)
	return WorkspaceScope{base: base, patterns: patterns}, err
}

// Root identifies the shared desktop even when the user opens a nested file.
func (w WorkspaceScope) Root() string { return w.base.Root }

// Discover asks Go which packages are commands for this platform. -find
// avoids loading dependencies while the developer is opening a project.
func Discover(ctx context.Context, path string, run GoCommand, sources ...Source) ([]Target, error) {
	w, err := ResolveWorkspace(ctx, path, run)
	if err != nil {
		return nil, err
	}
	targets, _, err := w.Commands(ctx, run, sources...)
	return targets, err
}

// RootMain returns a candidate for automatic opening, never a nested file.
func RootMain(dir string) string {
	path := filepath.Join(physicalDir(dir), mainFile)
	if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() {
		return path
	}
	return ""
}

// Commands also reports the active main.go of a sole command, if present.
// Use Go's file list so a build-excluded main.go cannot become the entry.
func (w WorkspaceScope) Commands(ctx context.Context, run GoCommand, sources ...Source) ([]Target, string, error) {
	files, err := w.base.buildSources(ctx, sources)
	if err != nil {
		return nil, "", err
	}
	pkgs, _, err := w.base.listPackages(ctx, run, files, "-find", w.patterns...)
	if err != nil {
		return nil, "", err
	}
	var targets []Target
	var problem, main string
	for _, p := range pkgs {
		if p.Error != nil && problem == "" {
			problem = p.Error.Err
		}
		if p.Name != "main" || p.Dir == "" || len(p.GoFiles)+len(p.CgoFiles) == 0 {
			continue
		}
		t := w.base
		t.Dir = p.Dir
		if p.Module != nil {
			t.Mod, t.ModulePath = p.Module.GoMod, p.Module.Path
		}
		targets = append(targets, t)
		if slices.Contains(p.GoFiles, mainFile) || slices.Contains(p.CgoFiles, mainFile) {
			main = filepath.Join(p.Dir, mainFile)
		}
	}
	if len(targets) == 0 {
		if problem != "" {
			return nil, "", fmt.Errorf("no Go command: %s", problem)
		}
		return nil, "", fmt.Errorf("%w in %s", ErrNoCommand, w.base.Root)
	}
	slices.SortFunc(targets, func(a, b Target) int { return strings.Compare(a.Label(), b.Label()) })
	if len(targets) != 1 {
		main = ""
	}
	return targets, main, ctx.Err()
}

func resolveScope(ctx context.Context, dir, path string, run GoCommand) (Target, []string, error) {
	data, err := run(ctx, dir, nil, "env", "-json", "GOWORK", "GOMOD")
	if err != nil {
		return Target{}, nil, err
	}
	var env struct{ GOWORK, GOMOD string }
	if err := json.Unmarshal(data, &env); err != nil {
		return Target{}, nil, fmt.Errorf("reading go env: %w", err)
	}

	if env.GOMOD == os.DevNull {
		env.GOMOD = ""
	}
	base := Target{Root: dir}
	var patterns []string
	switch {
	case env.GOWORK != "" && env.GOWORK != "off":
		base.Work = env.GOWORK
		base.Root = filepath.Dir(base.Work)
		data, err = run(ctx, base.Root, nil, "list", "-m", "-json")
		if err != nil {
			return Target{}, nil, err
		}
		modules, err := decodeList[module](ctx, data)
		if err != nil {
			return Target{}, nil, err
		}
		// An ancestor workspace can omit the module being opened. Keep
		// that module independent, just like a newly created program.
		useWorkspace := env.GOMOD == "" || SamePath(path, base.Root) || SamePath(path, base.Work)
		for _, m := range modules {
			if SamePath(m.GoMod, env.GOMOD) {
				useWorkspace = true
			}
			if m.Dir != "" {
				patterns = append(patterns, filepath.Join(m.Dir, "..."))
			}
		}
		if !useWorkspace {
			return Target{Root: filepath.Dir(env.GOMOD), Mod: env.GOMOD}, []string{"./..."}, nil
		}
		if len(patterns) == 0 {
			return Target{}, nil, errors.New("go.work has no modules")
		}
	case env.GOMOD != "":
		base.Mod = env.GOMOD
		base.Root = filepath.Dir(base.Mod)
		patterns = []string{"./..."}
	default:
		patterns = []string{"."}
	}
	return base, patterns, nil
}

func scope(ctx context.Context, path string, run GoCommand) (Target, []string, error) {
	if err := ctx.Err(); err != nil {
		return Target{}, nil, err
	}
	path, err := Resolve(path)
	if err != nil {
		return Target{}, nil, err
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return Target{}, nil, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return Target{}, nil, err
	}
	dir := path
	if !info.IsDir() {
		dir = filepath.Dir(path)
	}
	return resolveScope(ctx, dir, path, run)
}

// Matches requires the same command, module and workspace after discovery.
func (t Target) Matches(saved Target) bool {
	return SamePath(t.Dir, saved.Dir) && SamePath(t.Root, saved.Root) &&
		SamePath(t.Mod, saved.Mod) && SamePath(t.Work, saved.Work) && t.ModulePath == saved.ModulePath
}
