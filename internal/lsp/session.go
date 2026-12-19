package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/cliffom/turbo-go/internal/project"
	"github.com/cliffom/turbo-go/internal/runner"
)

const (
	initializeID      = -1
	restartLimit      = 3
	requestTimeout    = 15 * time.Second
	initializeTimeout = 30 * time.Second
)

type documentPath struct{ root, source string }

type session struct {
	ctx         context.Context
	cancel      context.CancelFunc
	output      io.Writer
	events      chan<- Event
	state       *State
	sdk, cache  string
	draftChecks map[string]string // request ID to draft URI
	scratch     map[string]string // draft key to private module directory
	files       map[string]File
	folders     map[string]documentPath // keyed by editor path
	pending     Request
	references  []location
	deadline    <-chan time.Time
	initialized bool
	syncKind    syncKind
}

// Run owns the process and all I/O until cancellation or retry exhaustion.
// A single-slot inbox allows the UI to replace stale work without waiting.
func Run(ctx context.Context, exe string, updates <-chan State, events chan<- Event) {
	run(ctx, exe, updates, events, time.Second)
}

func run(ctx context.Context, exe string, updates <-chan State, events chan<- Event, delay time.Duration) {
	var state State
	select {
	case <-ctx.Done():
		return
	case state = <-updates:
	}
	// The launch directory may contain a broken or unrelated Go workspace.
	roots, _ := runner.Go(ctx, os.TempDir(), []string{"GOWORK=off"}, "env", "GOROOT", "GOMODCACHE")
	sdk, cache, _ := strings.Cut(strings.TrimSpace(string(roots)), "\n")
	for failures := 0; ctx.Err() == nil; failures++ {
		started := time.Now()
		child, cancel := context.WithCancel(ctx)
		s := &session{ctx: child, cancel: cancel, events: events, state: &state, sdk: sdk, cache: cache, files: map[string]File{}, folders: map[string]documentPath{}}
		err := runner.LanguageServer(child, exe, func(in io.ReadCloser, out io.WriteCloser) error {
			s.output = out
			return s.serve(in, updates)
		})
		cancel()
		s.removeUnusedScratch(nil)
		if ctx.Err() != nil {
			return
		}
		// A short-lived process that repeatedly initializes then dies is
		// still a crash loop. Reset the retry budget only after stable service.
		if s.initialized && time.Since(started) > time.Minute {
			failures = 0
		}
		failed := failures >= restartLimit || errors.Is(err, os.ErrNotExist)
		status := fmt.Sprintf("gopls restarting (%d/%d)", failures+1, restartLimit)
		if failed {
			status = "gopls unavailable"
		}
		select {
		case events <- Event{Status: status, Failed: failed, Err: err}:
		case <-ctx.Done():
			return
		}
		if failed {
			return
		}
		state.Query = Request{}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay << failures):
		}
		select {
		case state = <-updates:
		default:
		}
	}
}

func (s *session) emit(e Event) {
	select {
	case s.events <- e:
	case <-s.ctx.Done():
	}
}

func (s *session) send(body object) error {
	// A wedged server may stop reading stdin, even during cancellation.
	timer := time.AfterFunc(requestTimeout, s.cancel)
	defer timer.Stop()
	return writeMessage(s.output, body)
}

func (s *session) notify(method string, params object) error {
	return s.send(object{"method": method, "params": params})
}

func (s *session) serve(in io.ReadCloser, updates <-chan State) error {
	incoming := make(chan message, 16)
	done := make(chan struct{})
	var readErr error
	go func() {
		defer close(done)
		r := bufio.NewReader(in)
		for {
			m, err := readMessage(r)
			if err != nil {
				readErr = err
				return
			}
			select {
			case incoming <- m:
			case <-s.ctx.Done():
				readErr = s.ctx.Err()
				return
			}
		}
	}()
	defer func() { s.cancel(); _ = in.Close(); <-done }()
	if err := s.initialize(); err != nil {
		return err
	}
	for {
		select {
		case <-s.ctx.Done():
			return s.ctx.Err()
		case <-done:
			return readErr
		case state := <-updates:
			*s.state = state
			if s.initialized {
				if err := s.sync(); err != nil {
					return err
				}
			}
		case m := <-incoming:
			if err := s.handle(m); err != nil {
				return err
			}
		case <-s.deadline:
			if !s.initialized {
				return errors.New("gopls initialization timed out")
			}
			s.emit(Event{ID: s.pending.ID, Err: errors.New("gopls request timed out")})
			if err := s.cancelQuery(); err != nil {
				return err
			}
		}
	}
}

func (s *session) initialize() error {
	folders, _, err := s.updateFolders(s.state.Files)
	if err != nil {
		return err
	}
	params := object{
		"processId": os.Getpid(), "workspaceFolders": folders,
		"initializationOptions": object{"symbolStyle": "Package"},
		"capabilities": object{
			"workspace": object{"workspaceFolders": true, "configuration": true, "workspaceEdit": object{"documentChanges": true}},
			"textDocument": object{
				"codeAction": object{"codeActionLiteralSupport": object{"codeActionKind": object{"valueSet": []string{organizeKind}}}},
				"hover":      object{"contentFormat": []string{"plaintext"}},
				"completion": object{"completionItem": object{
					"snippetSupport": false, "documentationFormat": []string{"plaintext"},
				}},
				"publishDiagnostics": object{"versionSupport": true},
			},
		},
	}
	s.deadline = time.After(initializeTimeout)
	return s.send(object{"id": initializeID, "method": "initialize", "params": params})
}

func (s *session) handle(m message) error {
	switch m.Method {
	case "":
		if len(m.ID) > 0 && m.ID[0] == '"' {
			s.draftDiagnostics(m)
			return nil
		}
		if string(m.ID) == strconv.Itoa(initializeID) {
			if m.Error != nil {
				return errors.New(m.Error.Message)
			}
			s.syncKind = serverSync(m.Result)
			s.initialized = true
			s.deadline = nil
			if err := s.notify("initialized", object{}); err != nil {
				return err
			}
			s.emit(Event{Ready: true})
			return s.sync()
		}
		if s.pending.ID != 0 && string(m.ID) == strconv.Itoa(s.wireID()) {
			if s.pending.Method == References && s.references == nil && m.Error == nil {
				var refs []location
				if err := json.Unmarshal(m.Result, &refs); err == nil && len(refs) != 0 {
					// LSP locations don't identify declarations. Compare with
					// uses only, including for symbols with multiple declarations.
					s.references = slices.Clone(refs[:min(len(refs), referenceLimit+1)])
					return s.sendReferences()
				}
			}
			s.emit(s.reply(m))
			s.references = nil
			s.pending = Request{}
			s.deadline = nil
		}
	case "textDocument/publishDiagnostics":
		var d struct {
			URI         string
			Version     int
			Diagnostics []Diagnostic
		}
		if json.Unmarshal(m.Params, &d) != nil {
			return nil
		}
		if f, ok := s.files[d.URI]; ok && d.Version == f.Version {
			// gopls can send an empty report before it has checked a draft.
			if len(d.Diagnostics) != 0 {
				delete(s.draftChecks, draftID(f))
			}
			s.emit(Event{Version: f.Version, Path: f.Path, Problems: d.Diagnostics})
		}
	case "workspace/configuration":
		var p struct{ Items []struct{ ScopeURI string } }
		if err := json.Unmarshal(m.Params, &p); err != nil {
			return err
		}
		configs := make([]object, len(p.Items))
		for i, item := range p.Items {
			config := object{"diagnosticsDelay": "250ms"}
			for _, dir := range s.scratch {
				if item.ScopeURI == uri(dir) {
					config["env"] = object{"GOWORK": "off"}
					break
				}
			}
			configs[i] = config
		}
		return s.send(object{"id": m.ID, "result": configs})
	default:
		if m.ID != nil {
			return s.send(object{"id": m.ID, "error": object{"code": -32601, "message": "Unsupported client request"}})
		}
	}
	return nil
}

// Editor versions are unique across windows. String IDs keep background
// diagnostics separate from numeric IDs for interactive requests.
func draftID(f File) string { return "draft-" + strconv.Itoa(f.Version) }

func (s *session) draftDiagnostics(m message) {
	var id string
	if json.Unmarshal(m.ID, &id) != nil {
		return
	}
	uri, ok := s.draftChecks[id]
	if !ok {
		return
	}
	delete(s.draftChecks, id)
	f, open := s.files[uri]
	var report struct{ Items []Diagnostic }
	if open && draftID(f) == id && m.Error == nil && json.Unmarshal(m.Result, &report) == nil && len(report.Items) != 0 {
		s.emit(Event{Version: f.Version, Path: f.Path, Problems: report.Items})
	}
}

func (s *session) removeUnusedScratch(active map[string]documentPath) {
	for key, dir := range s.scratch {
		if _, ok := active[key]; !ok {
			_ = os.RemoveAll(dir)
			delete(s.scratch, key)
		}
	}
}

func (s *session) library(path string) bool { return project.LibrarySource(path, s.sdk, s.cache) }
func (s *session) fileURI(path string) string {
	if doc, ok := s.folders[path]; ok {
		path = doc.source
	}
	return uri(path)
}

func (s *session) updateFolders(files []File) (added, removed []object, err error) {
	old, now := map[string]bool{}, map[string]bool{}
	for _, doc := range s.folders {
		old[doc.root] = true
	}
	next := map[string]documentPath{}
	for _, f := range files {
		if f.Preview {
			continue
		}
		doc, ok := s.folders[f.Path]
		if !ok {
			if !filepath.IsAbs(f.Path) {
				dir, err := project.ScratchModule()
				if err != nil {
					return nil, nil, err
				}
				if s.scratch == nil {
					s.scratch = make(map[string]string)
				}
				s.scratch[f.Path] = dir
				doc = documentPath{dir, filepath.Join(dir, "main.go")}
			} else {
				doc.root, doc.source, err = project.LanguagePaths(s.ctx, f.Path)
				if err != nil {
					return nil, nil, err
				}
			}
		}
		next[f.Path] = doc
		now[doc.root] = true
	}
	folder := func(path string) object { return object{"uri": uri(path), "name": filepath.Base(path)} }
	added, removed = []object{}, []object{}
	for root := range now {
		if !old[root] {
			added = append(added, folder(root))
		}
	}
	for root := range old {
		if !now[root] {
			removed = append(removed, folder(root))
		}
	}
	s.folders = next
	return added, removed, nil
}

func (s *session) wireID() int {
	if s.references != nil {
		// Keep the second reference lookup below the reserved initialization ID.
		return initializeID - s.pending.ID
	}
	return s.pending.ID
}

func (s *session) cancelQuery() error {
	id := s.wireID()
	s.references = nil
	s.deadline = nil
	s.pending = Request{}
	if id == 0 {
		return nil
	}
	return s.notify("$/cancelRequest", object{"id": id})
}

func (s *session) sync() error {
	q := s.state.Query
	if s.pending.ID != q.ID {
		if err := s.cancelQuery(); err != nil {
			return err
		}
	}
	added, removed, err := s.updateFolders(s.state.Files)
	if err != nil {
		return err
	}
	next := map[string]File{}
	for _, f := range s.state.Files {
		next[s.fileURI(f.Path)] = f
	}
	for id := range s.files {
		if _, ok := next[id]; !ok {
			delete(s.draftChecks, draftID(s.files[id]))
			if err := s.notify("textDocument/didClose", object{"textDocument": object{"uri": id}}); err != nil {
				return err
			}
		}
	}
	if len(added)+len(removed) > 0 {
		if err := s.notify("workspace/didChangeWorkspaceFolders", object{"event": object{"added": added, "removed": removed}}); err != nil {
			return err
		}
	}
	s.removeUnusedScratch(s.folders)
	for id, f := range next {
		old, ok := s.files[id]
		doc := object{"uri": id, "version": f.Version}
		switch {
		case !ok:
			doc["languageId"], doc["text"] = "go", f.Text
			err = s.notify("textDocument/didOpen", object{"textDocument": doc})
		case f.Version != old.Version && s.syncKind != syncNone:
			delete(s.draftChecks, draftID(old))
			// Only s.files reflects the last update sent. The UI can coalesce
			// any number of intermediate versions in the worker inbox.
			change := s.syncKind.change(old.Text, f.Text)
			err = s.notify("textDocument/didChange", object{"textDocument": doc, "contentChanges": []object{change}})
		}
		if err != nil {
			return err
		}
		if ok && f.Saved && (!old.Saved || old.Version != f.Version) {
			if err := s.notify("textDocument/didSave", object{"textDocument": object{"uri": id}}); err != nil {
				return err
			}
		}
	}
	// When restoring several overlays at once, gopls may publish problems
	// only for the last one. Request missing diagnostics for new drafts.
	if len(next) > 1 {
		for uri, f := range next {
			if _, open := s.files[uri]; open || filepath.IsAbs(f.Path) || f.Text == "" {
				continue
			}
			if s.draftChecks == nil {
				s.draftChecks = make(map[string]string)
			}
			s.draftChecks[draftID(f)] = uri
			params := object{"textDocument": object{"uri": uri}}
			if err := s.send(object{"id": draftID(f), "method": "textDocument/diagnostic", "params": params}); err != nil {
				return err
			}
		}
	}
	s.files = next
	if q.ID == 0 || q.ID == s.pending.ID {
		return nil
	}
	s.pending = q
	s.deadline = time.After(requestTimeout)
	switch q.Method {
	case PackageSymbols:
		return s.send(object{"id": q.ID, "method": "workspace/executeCommand", "params": object{
			"command": "gopls.package_symbols", "arguments": []object{{"URI": s.fileURI(q.Path)}},
		}})
	case WorkspaceSymbols:
		filter := strings.TrimSpace(q.Filter)
		if filter == "" {
			// An empty query returns nothing. A single quote selects the
			// gopls literal matcher with an empty substring, matching all.
			filter = "'"
		}
		return s.send(object{"id": q.ID, "method": "workspace/symbol", "params": object{"query": filter}})
	case References:
		return s.sendReferences()
	case OrganizeImports:
		start := object{"line": 0, "character": 0}
		return s.send(object{"id": q.ID, "method": "textDocument/codeAction", "params": object{
			"textDocument": object{"uri": s.fileURI(q.Path)},
			"range":        object{"start": start, "end": start},
			"context":      object{"diagnostics": []object{}, "only": []string{organizeKind}},
		}})
	}
	if q.Method == Resolve {
		id := s.fileURI(q.Path)
		if q.Target.Path != "" {
			id = s.fileURI(q.Target.Path)
		} else if q.Target.ImportPath == "" && !strings.Contains(q.Target.Owner, ".") {
			if pos, ok := completionQualifier(s.files[id], q.Position); ok {
				s.pending.Method = importDefinition
				return s.sendPosition(q.ID, Definition, id, pos)
			}
		}
		arg := object{"textDocument": object{"uri": id}, "target": q.Target.Owner, "pkgScope": q.Target.ImportPath}
		return s.send(object{"id": q.ID, "method": "workspace/executeCommand", "params": object{
			"command": "gopls.resolve_target", "arguments": []object{arg},
		}})
	}
	if q.Method == TypeDefinition {
		q.Position = receiverPosition(s.files[s.fileURI(q.Path)], q.Position)
	} else if q.Target.Label != "" {
		q.Path, q.Position = q.Target.Path, q.Target.Position
	} else if q.Method == Hover {
		q.Position = hoverPosition(s.files[s.fileURI(q.Path)], q.Position)
	}
	return s.sendPosition(q.ID, q.Method, s.fileURI(q.Path), q.Position)
}

func (s *session) sendPosition(id int, method Method, uri string, pos Position) error {
	var wire string
	switch method {
	case Definition:
		wire = "textDocument/definition"
	case TypeDefinition:
		wire = "textDocument/typeDefinition"
	case Hover:
		wire = "textDocument/hover"
	case Completion:
		wire = "textDocument/completion"
	default:
		return fmt.Errorf("unsupported position request %q", method)
	}
	return s.send(object{"id": id, "method": wire, "params": object{
		"textDocument": object{"uri": uri},
		"position":     object{"line": pos.Line, "character": pos.Character},
	}})
}
