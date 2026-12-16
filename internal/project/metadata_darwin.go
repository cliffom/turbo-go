package project

import (
	"errors"
	"syscall"
	"unsafe"
)

// Darwin's syscall package exports the trap numbers but no Go wrappers.
// Keep the ABI details from sys/xattr.h and sys/attr.h local to this file.
func checkMetadata(path string, st *syscall.Stat_t) error {
	if st.Flags != 0 {
		return errors.New("cannot preserve file flags")
	}
	p, err := syscall.BytePtrFromString(path)
	if err != nil {
		return err
	}

	// macOS may attach provenance even to a new temporary file. Leave
	// that attribute to the OS. Any longer name list is also unsupported.
	const provenance = "com.apple.provenance\x00"
	const xattrNoFollow = 1
	var names [len(provenance)]byte
	n, _, errno := syscall.Syscall6(syscall.SYS_LISTXATTR, uintptr(unsafe.Pointer(p)),
		uintptr(unsafe.Pointer(&names)), unsafe.Sizeof(names), xattrNoFollow, 0, 0)
	if errno != 0 && errno != syscall.ERANGE {
		return errno
	}
	if errno == syscall.ERANGE || n != 0 && string(names[:]) != provenance {
		return errors.New("cannot preserve extended attributes")
	}

	// ACLs aren't listed by listxattr. getattrlist returns the result
	// size and an attrreference (offset, length). The fixed header is
	// sufficient even when the ACL itself exceeds the buffer.
	const (
		fsoptNoFollow              = 1
		attrCommonExtendedSecurity = 0x00400000
	)
	attrs := struct {
		count, reserved                 uint16
		common, volume, dir, file, fork uint32
	}{count: 5, common: attrCommonExtendedSecurity}
	var acl struct{ size, offset, length uint32 }
	_, _, errno = syscall.Syscall6(syscall.SYS_GETATTRLIST, uintptr(unsafe.Pointer(p)),
		uintptr(unsafe.Pointer(&attrs)), uintptr(unsafe.Pointer(&acl)), unsafe.Sizeof(acl), fsoptNoFollow, 0)
	if errno != 0 {
		return errno
	}
	if acl.size < uint32(unsafe.Sizeof(acl)) || acl.length != 0 {
		return errors.New("cannot preserve access control list")
	}
	return nil
}

// Also detect in-place writes followed by restoration of the modification time.
func statusChanged(a, b *syscall.Stat_t) bool { return a.Ctimespec != b.Ctimespec }
