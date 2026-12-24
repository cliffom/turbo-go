// Package ide implements the terminal workspace.
package ide

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"weak"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/debug"
	"github.com/cliffom/turbo-go/internal/project"
	"github.com/cliffom/turbo-go/internal/runner"
	"github.com/cliffom/turbo-go/internal/terminal"
)

// The event loop is the sole owner of app and the tcell screen.
type app struct {
	prefix           pendingPrefix
	menuOrigin       bool
	index            helpIndex
	lang             language
	parsing          syntaxParser
	disk             diskMonitor
	clip             clipboard
	pasteOwner       pasteDestination
	inputInvalidated time.Time
	searchSession
	bundleVersions *project.BundleVersions
	versionResult  <-chan project.BundleVersions
	graphicsBundle string
	workspacePath  string
	priorView      string
	priorScroll    int
	screen         tcell.Screen
	cells          cellSurface
	modalCells     *tcell.CellBuffer
	lastModalCells weak.Pointer[tcell.CellBuffer]
	palette        palette
	mouse          pointer
	workspace
	persistence
	preferences          preferenceStore
	startup              <-chan startup
	cancelStartup        context.CancelFunc
	loading, queuedPaste bool
	queued               []tcell.Event
	savedTarget          project.Target
	target               project.Target
	watches              []string
	arguments            map[project.Target]programArguments
	lastExport           string
	targetHint           string
	targetList           []project.Target
	targetLabels         targetLabels
	lineNumbers          bool
	autoIdentifiers      bool
	identifiers          identifierCompletion
	underlineStyle       tcell.UnderlineStyle
	tabWidth             int
	targetOrigin         string
	discovery            <-chan discovery
	cancelDiscovery      context.CancelFunc
	discoveryEnded       time.Time
	batch                *batch
	source               *document
	navigation           <-chan navigation
	cancelNavigation     context.CancelFunc
	status, view         string
	markerNotice         markerNotice
	menu                 int
	menuPosition
	menuParent *menuPosition
	menuOwner  inputOwner
	dialogState
	closed                          []closedLocation
	recent                          project.History
	openHistory                     []string
	scans                           sync.WaitGroup
	results                         <-chan listing
	cancelScan                      context.CancelFunc
	items                           []string
	useProblems                     bool
	docked                          bool
	peek                            *diagnosticPreview
	previewResult                   <-chan navigation
	cancelPreview                   context.CancelFunc
	messageDir, failedPath          string
	switching, switchCanceled       bool
	skippingPaste                   bool
	selected, scroll, messageOffset int
	output                          string
	recall                          terminal.Recall
	paused                          *debug.Stop
	job                             *job
	updates                         chan update
	quit                            chan struct{}
	exiting, highlight, pasting     bool
	paste                           strings.Builder
}

func create(screen tcell.Screen) *app {
	a := &app{
		screen:          screen,
		cells:           screen,
		clip:            clipboard{access: runner.Clipboard},
		palette:         classicPalette(),
		menu:            -1,
		highlight:       true,
		lineNumbers:     true,
		autoIdentifiers: true,
		underlineStyle:  tcell.UnderlineStyleCurly,
		tabWidth:        project.DefaultTabWidth,
		updates:         make(chan update, 32),
		quit:            make(chan struct{}),
	}
	a.reset()
	return a
}

func (a *app) active() *document {
	if a.source != nil {
		return a.source
	}
	if a.lang.preview != nil {
		return a.lang.preview
	}
	return a.current()
}

// A missing frame has no navigation target. active still supplies a workspace
// document for callers such as language synchronization behind the pause.
func (a *app) navigationSource() *document {
	if a.paused != nil {
		return a.source
	}
	return a.active()
}

// A new stop can borrow the same document. Visiting the User Screen ends
// a pending stroke but leaves a search valid at the same stop.
type sourceOwner struct {
	doc   *document
	frame *debug.Stop
	job   *job
}

type inputOwner struct {
	sourceOwner
	view, workspace string
}

func (a *app) sourceOwner() sourceOwner {
	return sourceOwner{a.navigationSource(), a.paused, a.job}
}

func (a *app) inputOwner() inputOwner {
	return inputOwner{a.sourceOwner(), a.view, a.workspacePath}
}

// The terminal and job channels can both be ready. Remember the boundary
// even after redraw so queued input cannot reach the next surface.
func (a *app) invalidateInput() {
	a.inputInvalidated = time.Now()
	a.mouse.cancelAction()
}

func (a *app) invalidateNavigationDialog() {
	if a.navigationOwner.doc != nil || a.navigationOwner.frame != nil {
		if a.browse != nil {
			a.interruptNavigation()
			a.dismissLanguage()
		}
		a.invalidateInput()
		a.dialogState = dialogState{}
	}
}

func (a *app) validateInput() {
	owner := a.inputOwner()
	if a.menu >= 0 && a.menuOwner != owner {
		// Re-evaluate availability in place, but discard pending gestures
		// and input queued for the previous document, job or stop.
		a.menuOwner = owner
		a.invalidateInput()
	}
	stopping := a.job != nil && a.job.stopping
	if a.inspection != nil && (a.inspection.owner != owner.sourceOwner || stopping) {
		a.inspection.owner.doc.ClearMatch()
		a.inspection = nil
	}
	if a.prefix.owner != owner || a.lang.popup.visible() || a.menu >= 0 || a.prompt != "" || a.switching || a.draft != nil || a.acceptingInput() && a.prefix.notice == "" {
		a.prefix = pendingPrefix{}
	}
	// Locals belongs to the stop even while its source is loading.
	switch a.prompt {
	case promptLocals, promptStack, promptWatch, promptWatches, promptEvaluate, promptResult:
		owner.doc = a.navigationOwner.doc
	}
	if a.navigationOwner != owner || stopping {
		a.invalidateNavigationDialog()
	}
}

// Run initializes the terminal, processes events and restores the screen on exit.
func Run(ctx context.Context, s tcell.Screen, path string, clean, noMouse bool, toolsDir string) error {
	a := create(s)
	if err := s.Init(); err != nil {
		return err
	}
	defer s.Fini()
	defer a.shutdown()
	if s.Colors() <= 16 {
		a.palette = limitedPalette()
	}
	// tcell emits a basic underline first and adds extended styles for
	// xterm-like terminals. Keep a gutter cue if even the basic one is absent.
	a.underlineStyle = tcell.UnderlineStyleNone
	if ti, err := tcell.LookupTerminfo(os.Getenv("TERM")); err == nil && ti.Underline != "" {
		a.underlineStyle = tcell.UnderlineStyleSolid
		if ti.XTermLike && s.Colors() > 16 {
			a.underlineStyle = tcell.UnderlineStyleCurly
		}
	}
	s.EnablePaste()
	a.enableMouse(noMouse)
	events := make(chan tcell.Event, 32)
	a.scans.Go(func() { s.ChannelEvents(events, a.quit) })
	a.beginStartup(ctx, path, clean)
	a.graphicsBundle = filepath.Join(toolsDir, project.GraphicsBundle)
	a.startLanguage(filepath.Join(toolsDir, "gopls"))
	redraw := true
	for !a.exiting {
		a.scheduleDiskCheck()
		if redraw && !a.pasting {
			a.syncLanguage()
			a.draw()
		}
		redraw = true
		select {
		case <-ctx.Done():
			return nil
		case <-a.prefix.expires:
			a.prefix = pendingPrefix{}
		case result := <-a.preferences.loading:
			a.applyPreferences(result)
		case err := <-a.preferences.writing:
			a.preferencesWritten(err)
		case r := <-a.startup:
			if err := a.applyStartup(r); err != nil {
				return err
			}
		case err := <-a.clip.writing:
			a.copied(err)
		case result := <-a.clip.reading:
			a.pasted(result)
		case <-a.identifiers.due:
			a.checkIdentifier()
		case declaration := <-a.identifiers.checked:
			a.finishIdentifier(declaration)
		case <-a.disk.due:
			a.disk.due = nil
			redraw = false
		case result := <-a.disk.done:
			redraw = a.finishDiskCheck(result)
		case <-a.parsing.wakeup():
			// The next draw rechecks visibility before starting work.
		case names := <-a.parsing.done:
			a.finishParse(names)
		case event := <-a.lang.events:
			a.languageEvent(event)
		case <-a.terminalDamage():
		// Coalesced by the worker. The next draw reads the latest frame.
		case u := <-a.updates:
			a.update(u)
		case versions := <-a.versionResult:
			a.bundleVersions, a.versionResult = &versions, nil
		case result := <-a.previewResult:
			a.showPreview(result)
		case result := <-a.navigation:
			a.showLocation(result)
		case result := <-a.discovery:
			a.discovered(result)
		case n := <-a.progress:
			a.scanned = n
		case result := <-a.results:
			a.applyListing(result)
		case info := <-a.nextFileInfo():
			a.applyFileInfo(info)
		case ev, ok := <-events:
			if !ok {
				return nil
			}
			switch e := ev.(type) {
			case *tcell.EventError:
				return e
			case *tcell.EventResize:
				a.cancelDrag()
				a.resizeProgram()
				s.Sync()
			default:
				redraw = a.dispatchInput(ev)
			}
		}
	}
	return a.persist(ctx)
}

func (a *app) sourceFocused() bool {
	return a.topic == nil && !a.switching && a.prompt == "" && a.view == "" && a.menu < 0
}

func (a *app) sourceReadOnly() bool {
	return a.lang.preview != nil || a.job != nil
}

func (a *app) editable() bool {
	return a.sourceFocused() && !a.sourceReadOnly() && a.draft == nil
}

// shutdown joins the worker before the terminal is restored.
func (a *app) shutdown() {
	close(a.quit)
	a.clearRecall()
	a.identifiers.stop()
	a.disk.stop()
	a.parsing.stop()
	if a.lang.cancel != nil {
		a.lang.cancel()
	}
	a.cancelRead()
	a.stopStartup()
	a.stopNavigation()
	a.stopPreview()
	a.stopScan()
	a.stopDiscovery()
	// Drain the serialized writes, including a cut queued just before Exit.
	for a.clip.writing != nil {
		a.copied(<-a.clip.writing)
	}
	a.flushPreferences()
	a.scans.Wait()
	if a.job != nil {
		a.job.cancel()
		<-a.job.finished
		a.job.program.close()
	}
}
