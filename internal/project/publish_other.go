//go:build !darwin

package project

import "os"

func publishDirectory(stage, dir string) error {
	return os.Rename(stage, dir)
}
