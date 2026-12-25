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
	{project.HelloGraphics, "Hello Graphics", "Draw ten yellow rings.", "Change Yellow to LightCyan. Break on screen.Circle and press Ctrl+R at each stop to watch radius grow."},
	{project.ColorPalette, "Color Palette", "Compare the 16 VGA colors.", "Change the gap between swatches."},
	{project.RandomLines, "Random Lines", "Scatter colorful lines.", "Change the number of lines."},
	{project.Mandelbrot, "Mandelbrot", "Explore a fractal boundary.", "Raise the iteration limit to see more detail."},
	{project.BouncingBall, "Bouncing Ball", "Bounce a ball off four walls.", "Change dx for a faster ball. Break on x, dx = step and step with O."},
	{project.Starfield, "Starfield", "Fly through a field of stars.", "Increase the speed to fly faster."},
	{project.Paint, "Paint", "Drag or draw with arrow keys.", "Left drag or hold arrows. Space changes color and C clears. Increase radius in newBrush for a larger dot."},
	{project.BrickBreaker, "Brick Breaker", "Clear bricks with a paddle.", "Left and Right move. Space serves or restarts. Increase paddleWidth for easier catches. AnimateFixed runs the game at 60 ticks per second."},
	{project.PixelSprites, "Pixel Sprites", "Draw one creature at four scales.", "MustNewSprite panics if the built-in artwork is invalid.\nUse NewSprite for art from a file so you can handle errors.\nSwap a + for a * or change a palette color and run again.\nAdd a space at the start of every row. How far does each copy move at its scale?"},
	{project.DrawingSprites, "Drawing Sprites", "Capture hollow and shaded tiles.", "Change the outline color before the first Sprite(). Run again to see every copy change. Now change only the fill color. Which row changes?"},
	{project.DrawingLayers, "Drawing Layers", "Reuse a changing flower.", "After taking the snapshot with art.Sprite(), change LightRed to LightBlue and run again.\nWhich flowers change? Compare DrawSprite and DrawCanvas."},
	{project.DrawHouse, "Draw a House", "Shape a roof and a window.", "Move the roof peak from {320, 110} to {280, 90}. How do FillPolygon and Polygon keep the fill and outline together?\nTry 0 and 40 for the window radius."},
	{project.PieChart, "Pie Chart", "Compare a circle and an oval.", "Change angle from 90 to 60. Which slice grows?\nCompare the yellow PieSlice on the circle with the Sector on the oval. Watch the white arcs."},
	{project.TextScoreboard, "Text Scoreboard", "Align scores with TextSize.", "Change SCORES to TOP SCORES and 9 to 1000.\nHow does TextSize keep the heading centered and the scores aligned on the right?"},
	{project.RoadMap, "Road Map", "Draw a road and a dotted trail.", "Change the road width from 9 to 5.\nReplace LineDashed with LineDotted on the center line. Compare it with the trail."},
	{project.PatchworkQuilt, "Patchwork Quilt", "Fill patches with patterns.", "Change the first row of the diamond to 0b00111100. Where does the change repeat?\nTurn the stripes by replacing FillHorizontal with FillVertical."},
	{project.Skyline, "Skyline", "Use pens for walls and lights.", "Change the first height from 48 to 72. Restore 48 and set gap to 16.\nCompare LineBy and MoveBy. Which one leaves a gap between buildings?"},
	{project.Dashboard, "Split-Screen Dashboard", "Plot two graphs with View.", "Change leftPeak from 24 to 48 to lower the yellow peak.\nRestore 24. Change rightTop from 44 to 56 to move the cyan graph down."},
	{project.ConfirmQuit, "Confirm Quit", "Pause before quitting.", "Press Esc, then N to resume or Y to quit.\nSet HandleClose to false. What happens when you press Esc?"},
	{project.ColoringBook, "Coloring Book", "Compare two fill rules.", "Click a blue half. Press R to reset, then B for Boundary and click again.\nTry P for a pattern. Set openBorder to true and look for a leak."},
	{project.TechnicalDrawing, "Technical Drawing", "Style the rims and axes.", "Change Width from 2 to 4. Which edges move?\nRestore 2 and change the mask to 0b11000000. Compare the axes."},
	{project.ArcadeTitle, "Arcade Title Screen", "Align text with guide marks.", "Replace the title’s Arcade5x7() with graphics.BitmapFace{}.\nRestore it and change the score from 9 to 1000. Which edge stays put?"},
	{project.TileEditor, "Tile Editor", "Capture and stamp a tile.", "Click a tile. C captures it. E turns the source blue.\nClick the board. Which color did the stamp keep?\nS saves the board in memory. R resets. L reloads.\nUse -png garden.png in Run → Arguments to save to a new file."},
}

func (e graphicsExample) help() string {
	return e.name + " • " + e.description + "\n" + e.experiment
}

const graphicsGuide = `Ctrl+R runs main.go. Press Esc in the drawing (then Y in Confirm Quit). Esc on the User Screen returns to source.

Type screen. then Ctrl+K, M for completion. Ctrl+Q, H on a method name opens its Go documentation.

Pixels start at (0,0) in the upper left. X grows right and Y down. Drawing clips at the edges. Try 16 VGA colors or RGB(40,120,160).

Call one display method per program. Use Show for a picture or Animate for moving frames. The examples set titles with ShowWithOptions, AnimateWithOptions or AnimateFixed. Only the focused window takes graphics input. Switch to the terminal for Ctrl+C Stop.

For optional debugging use Ctrl+K, T to mark a line, Ctrl+P, R, D to debug, O to step and Ctrl+R to continue. Ctrl+P, D, L shows all Locals. A paused window may stop repainting.`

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
