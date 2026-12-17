package project

import "golang.org/x/sys/unix"

// A competing creator can claim even an empty directory during extraction.
func publishDirectory(stage, dir string) error {
	return unix.RenamexNp(stage, dir, unix.RENAME_EXCL)
}
