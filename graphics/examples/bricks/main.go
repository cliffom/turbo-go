// Command bricks is a one-ball game. Clear all five bands in a single rally.
package main

import (
	"fmt"
	"log"

	"github.com/cliffom/turbo-go/graphics"
)

const (
	width, height = 640, 480
	paddleWidth   = 100
	paddleY       = 442
	radius        = 5
	columns       = 8
	rows          = 5
	brickWidth    = 70
	brickHeight   = 22
	gap           = 5
	leftEdge      = (width - columns*(brickWidth+gap) + gap) / 2
	topEdge       = 64
)

type rally struct {
	paddle, x, y, dx, dy int
	cleared              [rows * columns]bool
	score                int
	playing              bool
}

func brick(i int) (int, int) {
	return leftEdge + i%columns*(brickWidth+gap), topEdge + i/columns*(brickHeight+gap)
}

func (r *rally) update(in graphics.Input) {
	if in.KeyDown(graphics.KeyLeft) {
		r.paddle = max(0, r.paddle-5)
	}
	if in.KeyDown(graphics.KeyRight) {
		r.paddle = min(width-paddleWidth, r.paddle+5)
	}
	if !r.playing {
		r.x, r.y = r.paddle+paddleWidth/2, paddleY-radius-1
		if !in.KeyPressed(graphics.KeySpace) {
			return
		}
		r.cleared = [rows * columns]bool{}
		r.score = 0
		r.dx, r.dy = 2, -3
		r.playing = true
	}
	r.move()
}

func (r *rally) move() {
	// Reflect before crossing the walls or the top face of the paddle.
	if r.x+r.dx < radius || r.x+r.dx >= width-radius {
		r.dx = -r.dx
	}
	if r.y+r.dy < radius {
		r.dy = -r.dy
	}
	x, y := r.x+r.dx, r.y+r.dy
	if r.dy > 0 && r.y+radius < paddleY && y+radius >= paddleY && x >= r.paddle && x < r.paddle+paddleWidth {
		r.dy = -r.dy
		if x < r.paddle+paddleWidth/3 {
			r.dx = -2
		}
		if x >= r.paddle+2*paddleWidth/3 {
			r.dx = 2
		}
		y = paddleY - radius - 1
	}
	for i, gone := range r.cleared {
		if gone {
			continue
		}
		bx, by := brick(i)
		if x+radius < bx || x-radius >= bx+brickWidth || y+radius < by || y-radius >= by+brickHeight {
			continue
		}
		r.cleared[i] = true
		r.score++
		if r.y+radius < by || r.y-radius >= by+brickHeight {
			r.dy = -r.dy
			y = r.y
		} else {
			r.dx = -r.dx
			x = r.x
		}
		break
	}
	r.x, r.y = x, y
	if y >= height+radius || r.score == len(r.cleared) {
		r.playing = false
	}
}

func (r *rally) draw(screen *graphics.Canvas) {
	screen.Clear(graphics.RGB(10, 14, 35))
	colors := [rows]graphics.Color{graphics.LightMagenta, graphics.LightRed, graphics.Yellow, graphics.LightGreen, graphics.LightCyan}
	screen.Text(leftEdge, 23, "SPECTRUM RALLY", graphics.LightCyan)
	screen.Text(480, 23, fmt.Sprintf("BRICKS %02d / %d", r.score, len(r.cleared)), graphics.White)
	for i, gone := range r.cleared {
		if gone {
			continue
		}
		x, y := brick(i)
		screen.FillRectangle(x, y, x+brickWidth-1, y+brickHeight-1, colors[i/columns])
		screen.Line(x+1, y, x+brickWidth-2, y, graphics.White)
	}
	if !r.playing {
		message := "LEFT / RIGHT  Move     SPACE  Serve     ESC  Exit"
		if r.score == len(r.cleared) {
			message = "ALL CLEAR!    SPACE  Play again"
		}
		screen.Text((width-7*len(message))/2, 300, message, graphics.Yellow)
	}
	screen.FillRectangle(r.paddle, paddleY, r.paddle+paddleWidth-1, paddleY+8, graphics.LightCyan)
	screen.FillCircle(r.x, r.y, radius, graphics.White)
}

func main() {
	screen, err := graphics.New(width, height)
	if err != nil {
		log.Fatal(err)
	}
	game := rally{paddle: (width - paddleWidth) / 2}
	err = screen.Animate(func(in graphics.Input) bool {
		game.update(in)
		game.draw(screen)
		return true
	})
	if err != nil {
		log.Fatal(err)
	}
}
