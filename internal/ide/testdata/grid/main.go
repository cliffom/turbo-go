// Command grid draws an animated PTY size probe with no module dependencies.
package main

import (
	"fmt"
	"os"
	"syscall"
	"time"
	"unsafe"
)

func main() {
	fmt.Print("\x1b[?1049h\x1b[?25l")
	for frame := 0; ; frame++ {
		var size [4]uint16
		if _, _, err := syscall.Syscall(syscall.SYS_IOCTL, os.Stdout.Fd(), syscall.TIOCGWINSZ, uintptr(unsafe.Pointer(&size))); err != 0 {
			panic(err)
		}
		rows, cols := size[0], size[1]
		fmt.Printf("\x1b[HA\x1b[1;%dHB\x1b[%d;1HC\x1b[%d;%dHD\x1b[2;1H%d %dx%d %d", cols, rows, rows, cols, os.Getpid(), cols, rows, frame)
		time.Sleep(40 * time.Millisecond)
	}
}
