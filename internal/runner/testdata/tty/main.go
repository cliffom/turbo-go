// Command tty exercises the child's controlling terminal on Darwin.
package main

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"syscall"
	"unsafe"
)

func ioctl(fd uintptr, op uintptr, ptr unsafe.Pointer) {
	if _, _, err := syscall.Syscall(syscall.SYS_IOCTL, fd, op, uintptr(ptr)); err != 0 {
		panic(err)
	}
}
func main() {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		panic(err)
	}
	defer tty.Close()
	var fg int32
	ioctl(tty.Fd(), syscall.TIOCGPGRP, unsafe.Pointer(&fg))
	if int(fg) != syscall.Getpgrp() {
		panic(fmt.Sprintf("foreground %d, group %d", fg, syscall.Getpgrp()))
	}
	var mode syscall.Termios
	for _, f := range []*os.File{os.Stdin, os.Stdout, os.Stderr} {
		ioctl(f.Fd(), syscall.TIOCGETA, unsafe.Pointer(&mode))
	}
	mode.Iflag &^= syscall.IXON | syscall.ICRNL | syscall.ISTRIP | syscall.INLCR | syscall.IGNCR
	mode.Lflag &^= syscall.ICANON | syscall.ECHO | syscall.ISIG
	mode.Cc[syscall.VMIN] = 1
	ioctl(tty.Fd(), syscall.TIOCSETA, unsafe.Pointer(&mode))
	var size [4]uint16
	ioctl(tty.Fd(), syscall.TIOCGWINSZ, unsafe.Pointer(&size))
	fmt.Fprintf(os.Stderr, "size %dx%d %s ready", size[1], size[0], os.Args[1])
	if len(os.Args) > 2 {
		for _, arg := range os.Args[2:] {
			count, err := strconv.Atoi(arg)
			if err != nil || count < 1 || count > 1<<20 {
				panic("invalid recording size")
			}
			buf := make([]byte, count)
			if _, err := io.ReadFull(os.Stdin, buf); err != nil {
				panic(err)
			}
			fmt.Printf("recorded %x", buf)
		}
		return
	}
	var key [1]byte
	if _, err := os.Stdin.Read(key[:]); err != nil {
		panic(err)
	}
	ioctl(tty.Fd(), syscall.TIOCGWINSZ, unsafe.Pointer(&size))
	fmt.Printf("key %x %dx%d done", key[0], size[1], size[0])
}
