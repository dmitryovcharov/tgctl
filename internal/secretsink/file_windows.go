//go:build windows

package secretsink

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ntStatusOf normalizes NtCreateFile / NtSetInformationFile errors to NTStatus.
// Deny relying on bare == against STATUS_* when wrappers surface Errno or wrap.
func ntStatusOf(err error) (windows.NTStatus, bool) {
	if err == nil {
		return 0, false
	}
	if st, ok := err.(windows.NTStatus); ok {
		return st, true
	}
	var st windows.NTStatus
	if errors.As(err, &st) {
		return st, true
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		u := uint32(errno)
		// Raw NTSTATUS severity bits sometimes appear as Errno.
		if u&0xC0000000 == 0xC0000000 {
			return windows.NTStatus(u), true
		}
	}
	return 0, false
}

func isNotFoundNT(err error) bool {
	if st, ok := ntStatusOf(err); ok {
		return st == windows.STATUS_OBJECT_NAME_NOT_FOUND || st == windows.STATUS_OBJECT_PATH_NOT_FOUND
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return errno == windows.ERROR_FILE_NOT_FOUND || errno == windows.ERROR_PATH_NOT_FOUND
	}
	return false
}

func isDirectoryNT(err error) bool {
	st, ok := ntStatusOf(err)
	return ok && st == windows.STATUS_FILE_IS_A_DIRECTORY
}

func isCollisionNT(err error) bool {
	st, ok := ntStatusOf(err)
	return ok && st == windows.STATUS_OBJECT_NAME_COLLISION
}

// Deliver publishes via temp-in-same-dir → FlushFileBuffers → atomic no-replace
// rename on a held directory handle. Atomic visibility ≠ power-loss durability.
func (f *FileSink) Deliver(operationID, username, token string) error {
	want, err := NewResult(operationID, username, token)
	if err != nil {
		return err
	}
	// Refuse ".." on the supplied path before ResolvePath normalization
	// (Deny Clean erasing junction\.. before the component walk sees it).
	if err := refuseSinkDotDotWindows(f.Path); err != nil {
		return err
	}
	resolved, err := ResolvePath(f.Path)
	if err != nil {
		return err
	}
	dir, err := openSinkDirWalk(resolved.AbsParent)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(dir)
	// FS check on the held directory handle (Deny pathname GetVolumeInformation TOCTOU).
	if err := refuseWindowsNTFSHandle(dir); err != nil {
		return err
	}

	exists, err := sinkDestExists(dir, resolved.Base)
	if err != nil {
		return err
	}
	if exists {
		// Windows session-native Must: existing dest → Exact no-replace refuse
		// (Deny idempotent Exact-match success as Close on this platform).
		return refuse(CodeDestExists, "sink dest exists; Deny overwrite")
	}
	return publishAbsentWindows(dir, resolved.Base, want)
}

func refuseWindowsNTFSHandle(h windows.Handle) error {
	double := windowsSinkFSDouble()
	if code, msg, uns := WindowsFSDisposition(double, ""); uns {
		return refuse(code, msg)
	}
	var fsName [64]uint16
	if err := windows.GetVolumeInformationByHandle(h, nil, 0, nil, nil, nil, &fsName[0], uint32(len(fsName))); err != nil {
		return refuse(CodePathUnsafe, "GetVolumeInformationByHandle failed")
	}
	name := windows.UTF16ToString(fsName[:])
	if code, msg, uns := WindowsFSDisposition(double, name); uns {
		return refuse(code, msg)
	}
	return nil
}

func windowsSinkFSDouble() string {
	return os.Getenv("TGCTL_WINDOWS_FS_DOUBLE")
}

func ntPathSink(abs string) string {
	abs = strings.ReplaceAll(abs, `/`, `\`)
	if strings.HasPrefix(abs, `\??\`) {
		return abs
	}
	return `\??\` + abs
}

func ntOpenSink(root windows.Handle, name string, access, share, disp, options uint32) (windows.Handle, error) {
	return ntOpenSinkSD(root, name, access, share, disp, options, nil)
}

// ntOpenSinkSD passes an optional create-time security descriptor (Deny
// inherit-then-heal on FILE_CREATE).
func ntOpenSinkSD(root windows.Handle, name string, access, share, disp, options uint32, sd *windows.SECURITY_DESCRIPTOR) (windows.Handle, error) {
	obj, err := windows.NewNTUnicodeString(name)
	if err != nil {
		return 0, refuse(CodePathUnsafe, err.Error())
	}
	oa := &windows.OBJECT_ATTRIBUTES{
		RootDirectory:      root,
		ObjectName:         obj,
		Attributes:         windows.OBJ_CASE_INSENSITIVE,
		SecurityDescriptor: sd,
	}
	oa.Length = uint32(unsafe.Sizeof(*oa))
	var iosb windows.IO_STATUS_BLOCK
	var alloc int64
	var h windows.Handle
	err = windows.NtCreateFile(&h, access, oa, &iosb, &alloc, windows.FILE_ATTRIBUTE_NORMAL, share, disp, options, 0, 0)
	if err != nil {
		return 0, err
	}
	return h, nil
}

func handleReparse(h windows.Handle) (bool, error) {
	var fi windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &fi); err != nil {
		return false, refuse(CodePathUnsafe, err.Error())
	}
	return fi.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0, nil
}

// refuseSinkDotDotWindows refuses ".." before any lexical Clean (Deny
// junction\.. collapsing past an unvalidated reparse component).
func refuseSinkDotDotWindows(path string) error {
	path = strings.ReplaceAll(path, `/`, `\`)
	for _, part := range strings.Split(path, `\`) {
		if part == ".." {
			return refuse(CodePathUnsafe, "sink path contains ..")
		}
	}
	return nil
}

// refuseDriveRelativeWindows Exact-refuses bare X: and X:foo (no slash after volume).
func refuseDriveRelativeWindows(abs string) error {
	abs = strings.ReplaceAll(abs, `/`, `\`)
	vol := filepath.VolumeName(abs)
	if vol == "" {
		return refuse(CodePathUnsafe, "sink path missing volume")
	}
	rest := strings.TrimPrefix(abs, vol)
	// Bare drive letter "C:" (rest empty on a DOS volume) is drive-relative.
	if len(vol) == 2 && vol[1] == ':' && rest == "" {
		return refuse(CodePathUnsafe, "drive-relative path refused; require rooted volume path")
	}
	if rest != "" && !strings.HasPrefix(rest, `\`) {
		return refuse(CodePathUnsafe, "drive-relative path refused; require rooted volume path")
	}
	return nil
}

// splitWinPathComponents splits on the Windows path separator (single `\`).
// Deny splitting on `\\` (would treat multi-component paths as one NT name).
func splitWinPathComponents(rest string) []string {
	return strings.Split(rest, string(filepath.Separator))
}

func openSinkDirWalk(absDir string) (windows.Handle, error) {
	// Normalize separators only — Deny filepath.Clean before component walk
	// (junction\.. must remain visible so the reparse component is opened).
	absDir = strings.ReplaceAll(absDir, `/`, `\`)
	if err := refuseSinkDotDotWindows(absDir); err != nil {
		return 0, err
	}
	if err := refuseDriveRelativeWindows(absDir); err != nil {
		return 0, err
	}
	vol := filepath.VolumeName(absDir)
	if vol == "" {
		return 0, refuse(CodePathUnsafe, "sink path missing volume")
	}
	rest := strings.TrimPrefix(absDir, vol)
	rest = strings.TrimPrefix(rest, `\`)
	parts := make([]string, 0, 8)
	for _, part := range splitWinPathComponents(rest) {
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			return 0, refuse(CodePathUnsafe, "sink path contains ..")
		}
		parts = append(parts, part)
	}
	// Parent is volume root → Exact refuse (Deny heal-via-applyUserOnlyACL on root).
	if len(parts) == 0 {
		return 0, refuse(CodePathUnsafe, "sink parent must not be volume root")
	}
	// Volume root + shared ancestors: reparse/TOCTOU only while held.
	// ACL “user-only” is cross-user isolation at the sink leaf boundary —
	// Deny refuseNonUserACL on C:\Users / profile ancestors (would reject safe per-user sinks).
	root, err := ntOpenSink(0, ntPathSink(vol+`\`),
		windows.FILE_GENERIC_READ|windows.READ_CONTROL,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		windows.FILE_OPEN,
		windows.FILE_DIRECTORY_FILE|windows.FILE_OPEN_REPARSE_POINT|windows.FILE_SYNCHRONOUS_IO_NONALERT)
	if err != nil {
		return 0, refuse(CodePathUnsafe, "open sink volume: "+err.Error())
	}
	reparse, rerr := handleReparse(root)
	if rerr != nil {
		_ = windows.CloseHandle(root)
		return 0, rerr
	}
	if reparse {
		_ = windows.CloseHandle(root)
		return 0, refuse(CodePathSymlink, "sink volume root is a reparse point")
	}
	// Leaf needs READ_CONTROL + WRITE_DAC for refuseNonUserACL / applyUserOnlyACL
	// (FILE_GENERIC_* alone do not grant WRITE_DAC — Deny Access-denied ACL heal).
	access := uint32(windows.FILE_GENERIC_READ | windows.FILE_GENERIC_WRITE |
		windows.READ_CONTROL | windows.WRITE_DAC | windows.SYNCHRONIZE)
	cur := root
	for _, part := range parts {
		nfd, err := ntOpenSink(cur, part, access,
			windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
			windows.FILE_OPEN,
			windows.FILE_DIRECTORY_FILE|windows.FILE_OPEN_REPARSE_POINT|windows.FILE_SYNCHRONOUS_IO_NONALERT)
		if err != nil {
			_ = windows.CloseHandle(cur)
			return 0, refuse(CodePathUnsafe, err.Error())
		}
		// Every path component reparse-validated while parent held (Deny component-swap TOCTOU).
		reparse, rerr := handleReparse(nfd)
		if rerr != nil {
			_ = windows.CloseHandle(nfd)
			_ = windows.CloseHandle(cur)
			return 0, rerr
		}
		if reparse {
			_ = windows.CloseHandle(nfd)
			_ = windows.CloseHandle(cur)
			return 0, refuse(CodePathSymlink, "sink path reparse/junction/symlink component")
		}
		_ = windows.CloseHandle(cur)
		cur = nfd
	}
	// ACL cross-user isolation at sink leaf only (Deny heal-before-check).
	if err := refuseNonUserACL(cur); err != nil {
		_ = windows.CloseHandle(cur)
		return 0, err
	}
	if err := applyUserOnlyACL(cur); err != nil {
		_ = windows.CloseHandle(cur)
		return 0, err
	}
	return cur, nil
}

func sinkDestExists(dir windows.Handle, base string) (bool, error) {
	h, err := ntOpenSink(dir, base,
		windows.FILE_GENERIC_READ|windows.SYNCHRONIZE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		windows.FILE_OPEN,
		windows.FILE_NON_DIRECTORY_FILE|windows.FILE_OPEN_REPARSE_POINT|windows.FILE_SYNCHRONOUS_IO_NONALERT)
	if err != nil {
		// Absent dest → proceed to temp+no-replace publish (Deny misclassifying
		// not-found NTSTATUS/Errno as CodePathUnsafe).
		if isNotFoundNT(err) {
			return false, nil
		}
		// Existing directory at dest basename → Exact no-replace refuse.
		if isDirectoryNT(err) {
			return true, refuse(CodeDestExists, "sink dest exists (directory); Deny overwrite")
		}
		return false, refuse(CodePathUnsafe, err.Error())
	}
	defer windows.CloseHandle(h)
	reparse, rerr := handleReparse(h)
	if rerr != nil {
		return true, rerr
	}
	if reparse {
		return true, refuse(CodePathSymlink, "sink dest is a reparse point")
	}
	return true, nil
}

func publishAbsentWindows(dir windows.Handle, base string, want Result) (retErr error) {
	payload, err := want.MarshalJSONBytes()
	if err != nil {
		return err
	}
	tmp, err := freshSinkTemp()
	if err != nil {
		return err
	}
	sd, err := userOnlySecurityDescriptor()
	if err != nil {
		return err
	}
	h, err := ntOpenSinkSD(dir, tmp,
		windows.FILE_GENERIC_READ|windows.FILE_GENERIC_WRITE|windows.DELETE|windows.SYNCHRONIZE,
		0,
		windows.FILE_CREATE,
		windows.FILE_NON_DIRECTORY_FILE|windows.FILE_OPEN_REPARSE_POINT|windows.FILE_SYNCHRONOUS_IO_NONALERT,
		sd)
	if err != nil {
		return refuse(CodeWriteFailed, "create sink temp failed")
	}
	cleanup := true
	defer func() {
		if cleanup {
			var iosb windows.IO_STATUS_BLOCK
			var disp uint32 = 1
			_ = windows.NtSetInformationFile(h, &iosb, (*byte)(unsafe.Pointer(&disp)), 4, windows.FileDispositionInformation)
			_ = windows.CloseHandle(h)
		}
	}()
	var written uint32
	off := 0
	for off < len(payload) {
		if err := windows.WriteFile(h, payload[off:], &written, nil); err != nil {
			return refuse(CodeWriteFailed, "write sink temp failed")
		}
		if written == 0 {
			return refuse(CodeWriteFailed, "short write to sink temp")
		}
		off += int(written)
	}
	if err := windows.FlushFileBuffers(h); err != nil {
		return refuse(CodeWriteFailed, "FlushFileBuffers sink temp failed")
	}
	// Prove full payload on the exclusive temp handle BEFORE publish rename
	// (atomic visibility: consumers never see a partial dest basename).
	if _, err := windows.Seek(h, 0, 0); err != nil {
		return refuse(CodeWriteFailed, "rewind sink temp failed")
	}
	pre, err := readAllFromHandle(h)
	if err != nil {
		return err
	}
	got, err := ParseResult(pre)
	if err != nil {
		return err
	}
	if !got.Equal(want) {
		return refuse(CodeResultMismatch, "sink temp content does not Exact-match before rename")
	}
	if err := renameSinkNoReplace(h, dir, base); err != nil {
		if isCollisionNT(err) {
			return refuse(CodeDestExists, "sink dest appeared during publish; Deny overwrite")
		}
		return refuse(CodeWriteFailed, "atomic no-replace rename failed")
	}
	cleanup = false
	_ = windows.CloseHandle(h)
	return nil
}

func readAllFromHandle(h windows.Handle) ([]byte, error) {
	var fi windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &fi); err != nil {
		return nil, refuse(CodePathUnsafe, err.Error())
	}
	size := int64(fi.FileSizeHigh)<<32 | int64(fi.FileSizeLow)
	if size == 0 {
		return nil, refuse(CodeSchemaInvalid, "empty sink file")
	}
	buf := make([]byte, size)
	var n uint32
	off := 0
	for off < len(buf) {
		if err := windows.ReadFile(h, buf[off:], &n, nil); err != nil && n == 0 {
			return nil, refuse(CodePathUnsafe, err.Error())
		}
		if n == 0 {
			break
		}
		off += int(n)
	}
	return buf[:off], nil
}

func readSinkRelative(dir windows.Handle, base string) ([]byte, error) {
	h, err := ntOpenSink(dir, base,
		windows.FILE_GENERIC_READ|windows.SYNCHRONIZE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		windows.FILE_OPEN,
		windows.FILE_NON_DIRECTORY_FILE|windows.FILE_OPEN_REPARSE_POINT|windows.FILE_SYNCHRONOUS_IO_NONALERT)
	if err != nil {
		return nil, refuse(CodePathUnsafe, err.Error())
	}
	defer windows.CloseHandle(h)
	reparse, rerr := handleReparse(h)
	if rerr != nil {
		return nil, rerr
	}
	if reparse {
		return nil, refuse(CodePathSymlink, "sink dest is a reparse point")
	}
	var fi windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &fi); err != nil {
		return nil, refuse(CodePathUnsafe, err.Error())
	}
	size := int64(fi.FileSizeHigh)<<32 | int64(fi.FileSizeLow)
	if size == 0 {
		return nil, refuse(CodeSchemaInvalid, "empty sink file")
	}
	buf := make([]byte, size)
	var n uint32
	off := 0
	for off < len(buf) {
		if err := windows.ReadFile(h, buf[off:], &n, nil); err != nil && n == 0 {
			return nil, refuse(CodePathUnsafe, err.Error())
		}
		if n == 0 {
			break
		}
		off += int(n)
	}
	return buf[:off], nil
}

type sinkRenameInfo struct {
	ReplaceIfExists uint32
	RootDirectory   windows.Handle
	FileNameLength  uint32
	FileName        [1]uint16
}

func renameSinkNoReplace(h, dir windows.Handle, newName string) error {
	nameUTF16, err := windows.UTF16FromString(newName)
	if err != nil {
		return err
	}
	fileNameLen := len(nameUTF16)*2 - 2
	var dummy sinkRenameInfo
	bufferSize := int(unsafe.Offsetof(dummy.FileName)) + fileNameLen
	buffer := make([]byte, bufferSize)
	info := (*sinkRenameInfo)(unsafe.Pointer(&buffer[0]))
	info.ReplaceIfExists = 0 // Deny replace-if-exists
	info.RootDirectory = dir // same held dest directory — Deny unbound basename rename
	info.FileNameLength = uint32(fileNameLen)
	copy((*[windows.MAX_LONG_PATH]uint16)(unsafe.Pointer(&info.FileName[0]))[:fileNameLen/2:fileNameLen/2], nameUTF16)
	var iosb windows.IO_STATUS_BLOCK
	return windows.NtSetInformationFile(h, &iosb, &buffer[0], uint32(bufferSize), windows.FileRenameInformation)
}

func freshSinkTemp() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", refuse(CodeWriteFailed, "entropy for sink temp failed")
	}
	return TempPrefix + hex.EncodeToString(b[:]), nil
}
