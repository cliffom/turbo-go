package main

import "testing"

func TestRally(t *testing.T) {
	r := rally{x: width / 2, y: paddleY - radius - 1, dx: 2, dy: -3, playing: true}
	for range height {
		r.move()
		if r.score != 0 {
			break
		}
	}
	if r.score != 1 || r.dy < 0 {
		t.Fatal("missed brick", r)
	}
	r.paddle = width / 2
	r.x, r.y = r.paddle+5, paddleY-radius-1
	r.move()
	if r.dy >= 0 || r.dx >= 0 {
		t.Fatal("left paddle edge", r)
	}
	r.x, r.y, r.dy = 10, paddleY-radius-1, 3
	for range height - paddleY {
		r.move()
	}
	if r.playing {
		t.Fatal("missed paddle did not end rally")
	}
	for i := range r.cleared {
		r.cleared[i] = true
	}
	r.cleared[0] = false
	r.score = len(r.cleared) - 1
	r.x, r.y, r.dy = leftEdge+brickWidth/2, topEdge+brickHeight+radius, -3
	r.playing = true
	r.move()
	if r.playing || r.score != len(r.cleared) {
		t.Fatal("last brick", r)
	}
}
