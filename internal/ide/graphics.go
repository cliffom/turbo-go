package ide

import (
	"context"
	"path/filepath"

	"github.com/cliffom/turbo-go/internal/project"
)

func (a *app) copyingGraphics() bool {
	return a.prompt == promptNewGraphics && a.results != nil
}

func (a *app) startGraphics(dir string) {
	open := make([]string, 0, len(a.windows))
	for _, d := range a.windows {
		if d.path != "" {
			open = append(open, d.path)
		}
	}
	bundle := a.graphicsBundle
	example := project.GraphicsStarter
	if a.parent != nil {
		example = graphicsExamples[a.parent.exampleIndex].source
	}
	a.stopScan()
	a.formState = formState{}
	a.problem = ""
	ctx, cancel := context.WithCancel(context.Background())
	// Unlike a directory scan, an abandoned result needs cleanup. Hand
	// ownership to the UI only when it actually receives this result.
	ch := make(chan listing)
	a.results, a.cancelScan = ch, cancel
	a.scans.Go(func() {
		p, err := project.StageGraphics(ctx, bundle, dir, open, example)
		select {
		case ch <- listing{graphics: p, err: err}:
		case <-ctx.Done():
			if p != nil {
				p.Discard()
			}
		}
	})
}

func (a *app) finishGraphics(result listing) {
	p := result.graphics
	if a.prompt != promptNewGraphics {
		if p != nil {
			a.scans.Go(p.Discard)
		}
		return
	}
	a.invalidateInput()
	a.formState = formState{}
	if result.err != nil {
		a.problem = result.err.Error()
		return
	}
	if err := p.Publish(); err != nil {
		a.scans.Go(p.Discard)
		a.problem = pathError(err)
		return
	}
	path := filepath.Join(p.Target.Dir, "main.go")
	d := loadedDocument(path, p.Main)
	d.openedFrom = path
	a.addOpened(d)
	a.pruneHistory()
	a.recent.Remember(path)
	a.setTarget(p.Target)
	a.dialogState = dialogState{}
	a.view, a.status = "", ""
}

type graphicsExample struct {
	source                        project.GraphicsExample
	name, description, experiment string
}

var graphicsExamples = []graphicsExample{
	{project.HelloGraphics, "Hello Graphics", "Draw ten yellow rings.", "Change Yellow to LightCyan. Break on radius += 20 and step with O."},
	{project.ColorPalette, "Color Palette", "Compare the 16 VGA colors.", "Change the gap between swatches."},
	{project.RandomLines, "Random Lines", "Scatter colorful lines.", "Change the number of lines."},
	{project.Mandelbrot, "Mandelbrot", "Explore a fractal boundary.", "Raise the iteration limit to see more detail."},
	{project.BouncingBall, "Bouncing Ball", "Bounce a ball off four walls.", "Change dx for a faster ball. Break on x, dx = step and step with O."},
	{project.Starfield, "Starfield", "Fly through a field of stars.", "Increase the speed to fly faster."},
	{project.Paint, "Paint", "Drag or draw with arrow keys.", "Left drag or hold arrows. Space changes color and C clears. Try a larger brush radius."},
	{project.BrickBreaker, "Brick Breaker", "Clear bricks with a paddle.", "Left and Right move. Space serves or restarts. Try a wider paddle."},
	{project.PixelSprites, "Pixel Sprites", "Draw one creature at four scales.", "Swap a + for a * and run again. Change a palette color to recolor one row.\nAdd a space to the beginning of every row. What happens to the creature's position? Try changing the scale, too."},
	{project.DrawingSprites, "Drawing Sprites", "Capture hollow and shaded tiles.", "Change the outline color before the first Sprite(). Run again to see every copy change. Now change only the fill color. Which row changes?"},
	{project.DrawingLayers, "Drawing Layers", "Reuse a changing flower.", "Change the drawing on the small canvas after taking the snapshot. Try replacing LightRed with LightBlue. Which flowers change when you run the program?"},
}

func (e graphicsExample) help() string {
	return e.name + " • " + e.description + "\n" + e.experiment
}

const graphicsGuide = `Ctrl+R runs main.go. Esc closes the drawing, then Esc in the User Screen returns to source. In the New Graphics Project starter, change graphics.Yellow to graphics.LightCyan and run again.

Type screen. then Ctrl+K, M for completion. Ctrl+Q, H on Circle opens its Go documentation.

Pixels start at (0,0) in the upper left. X grows right and Y down. Drawing clips at the edges. Try 16 VGA colors or RGB(40,120,160).

Call Show once for a picture or Animate once for moving frames. Clear each frame to avoid trails. Only the focused window takes graphics input. Switch to the terminal for Ctrl+C Stop.

For optional debugging use Ctrl+K, T to mark a line, Ctrl+R to run, O to step and Ctrl+R to continue. Ctrl+P, D, L shows all Locals. A paused window may stop repainting.`

func (a *app) graphicsExamplesForm() form {
	_, h := a.screen.Size()
	choose := func() {
		parent := a.dialogState
		a.dialogState = dialogState{prompt: promptNewGraphics, parent: &parent}
	}
	return form{formState: &a.formState, title: "Graphics Examples", width: 64,
		list: &formList{title: "Examples", index: &a.exampleIndex, count: len(graphicsExamples),
			page: listPage(h, 0, len(graphicsExamples)), open: choose,
			row: func(i, width int) string { return shortName(graphicsExamples[i].name, width) }},
		detail:  graphicsExamples[a.exampleIndex].description,
		buttons: []formButton{{markedLabel("&Choose"), choose}, a.cancelButton(), a.helpButton()},
	}
}
