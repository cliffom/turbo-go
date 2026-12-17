package main

import "testing"

func TestBounce(t *testing.T) {
	for _, size := range []int{width, height} {
		position, velocity := size/2, 3
		reversals := 0
		for range size {
			next, speed := step(position, velocity, size)
			if next-radius < 0 || next+radius >= size {
				t.Fatal("ball clipped", position, next)
			}
			if speed != velocity {
				if speed != -velocity || (next != radius && next != size-1-radius) {
					t.Fatal("early bounce", next, speed)
				}
				reversals++
			} else if next != position+velocity {
				t.Fatal("missed step", position, next)
			}
			position, velocity = next, speed
		}
		if reversals != 3 {
			t.Fatal("reversals", reversals)
		}
	}
}
