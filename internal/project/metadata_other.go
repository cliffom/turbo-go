//go:build !darwin

package project

import "syscall"

// The supported release target is macOS. Unix development builds still
// apply the common mode, link and ownership checks.
func checkMetadata(_ string, _ *syscall.Stat_t) error { return nil }

func statusChanged(a, b *syscall.Stat_t) bool { return a.Gid != b.Gid }
