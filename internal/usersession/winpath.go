//go:build windows

package usersession

import (
	"errors"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

func ntPath(abs string) string {
	abs = strings.ReplaceAll(abs, `/`, `\`)
	if strings.HasPrefix(abs, `\??\`) {
		return abs
	}
	return `\??\` + abs
}

func ntOpen(root windows.Handle, name string, access, share, disp, options uint32) (windows.Handle, error) {
	return ntOpenSD(root, name, access, share, disp, options, nil)
}

// ntOpenSD is NtCreateFile with an optional create-time security descriptor.
// Pass a protected user-only SD on FILE_CREATE / FILE_OPEN_IF so the object
// never briefly inherits a cross-user parent DACL (Deny inherit-then-heal).
func ntOpenSD(root windows.Handle, name string, access, share, disp, options uint32, sd *windows.SECURITY_DESCRIPTOR) (windows.Handle, error) {
	obj, err := windows.NewNTUnicodeString(name)
	if err != nil {
		return 0, pathRefuse(RefuseUnsafePath, err.Error())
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

func handleIsReparse(h windows.Handle) (bool, error) {
	var fi windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &fi); err != nil {
		return false, pathRefuse(RefuseUnsafePath, err.Error())
	}
	return fi.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0, nil
}

func refuseIfReparse(h windows.Handle, label string) error {
	ok, err := handleIsReparse(h)
	if err != nil {
		return err
	}
	if ok {
		return pathRefuse(RefuseReparse, "reparse/junction/symlink component: "+label)
	}
	return nil
}

// ntStatusOf normalizes Nt* API errors to NTStatus (Deny bare == when Errno-wrapped).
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

func isSharingNT(err error) bool {
	st, ok := ntStatusOf(err)
	return ok && st == windows.STATUS_SHARING_VIOLATION
}

func isCollisionNT(err error) bool {
	st, ok := ntStatusOf(err)
	return ok && st == windows.STATUS_OBJECT_NAME_COLLISION
}

// refuseDriveRelativeWindows Exact-refuses bare X: and X:foo (no slash after volume).
// VolumeName("C:foo") is "C:" — walking from C:\ would silently change semantics.
func refuseDriveRelativeWindows(abs string) error {
	abs = strings.ReplaceAll(abs, `/`, `\`)
	vol := filepath.VolumeName(abs)
	if vol == "" {
		return pathRefuse(RefuseUnsafePath, "session path missing volume")
	}
	rest := strings.TrimPrefix(abs, vol)
	// Bare drive letter "C:" (rest empty on a DOS volume) is drive-relative.
	if len(vol) == 2 && vol[1] == ':' && rest == "" {
		return pathRefuse(RefuseUnsafePath, "drive-relative path refused; require rooted volume path")
	}
	// Rooted forms: C:\… or \\server\share\… — rest starts with sep.
	if rest != "" && !strings.HasPrefix(rest, `\`) {
		return pathRefuse(RefuseUnsafePath, "drive-relative path refused; require rooted volume path")
	}
	return nil
}

// splitWinPathComponents splits on the Windows path separator (single `\`).
// Deny splitting on `\\` (would treat multi-component paths as one NT name).
func splitWinPathComponents(rest string) []string {
	return strings.Split(rest, string(filepath.Separator))
}

// parseRootedWinParts returns volume + non-empty components under a rooted path.
func parseRootedWinParts(abs string) (vol string, parts []string, err error) {
	abs = strings.ReplaceAll(abs, `/`, `\`)
	if err := refuseDriveRelativeWindows(abs); err != nil {
		return "", nil, err
	}
	vol = filepath.VolumeName(abs)
	if vol == "" {
		return "", nil, pathRefuse(RefuseUnsafePath, "session path missing volume")
	}
	rest := strings.TrimPrefix(abs, vol)
	rest = strings.TrimPrefix(rest, `\`)
	for _, part := range splitWinPathComponents(rest) {
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			return "", nil, pathRefuse(RefuseUnsafePath, "session path contains ..")
		}
		parts = append(parts, part)
	}
	return vol, parts, nil
}

// openVolumeRoot opens volume root for reparse + held relative walk.
// ACL cross-user isolation is at the session leaf — Deny refuseNonUserACL on
// volume root / shared profile ancestors.
func openVolumeRoot(vol string) (windows.Handle, error) {
	rootPath := vol + `\`
	h, err := ntOpen(0, ntPath(rootPath), windows.FILE_GENERIC_READ|windows.READ_CONTROL,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		windows.FILE_OPEN, windows.FILE_DIRECTORY_FILE|windows.FILE_OPEN_REPARSE_POINT|windows.FILE_SYNCHRONOUS_IO_NONALERT)
	if err != nil {
		return 0, pathRefuse(RefuseUnsafePath, "open volume root: "+err.Error())
	}
	if err := refuseIfReparse(h, rootPath); err != nil {
		_ = windows.CloseHandle(h)
		return 0, err
	}
	return h, nil
}

// openDirRelativeWalk opens absDir by walking each component relative to the
// previous held directory handle (NtCreateFile RootDirectory). Reparse on every
// component; ACL user-only only at the session leaf (cross-user isolation).
func openDirRelativeWalk(absDir string) (windows.Handle, error) {
	// Normalize then refuse ".." — Deny filepath.Clean collapsing junction\..
	absDir = strings.ReplaceAll(absDir, `/`, `\`)
	if err := refuseDotDotComponents(absDir); err != nil {
		return 0, err
	}
	vol, parts, err := parseRootedWinParts(absDir)
	if err != nil {
		return 0, err
	}
	if len(parts) == 0 {
		return 0, pathRefuse(RefuseUnsafePath, "session at volume root")
	}
	cur, err := openVolumeRoot(vol)
	if err != nil {
		return 0, err
	}
	built := vol + `\`
	for _, part := range parts {
		built = built + part + `\`
		nfd, err := ntOpen(cur, part,
			windows.FILE_GENERIC_READ|windows.FILE_GENERIC_WRITE|windows.SYNCHRONIZE,
			windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
			windows.FILE_OPEN,
			windows.FILE_DIRECTORY_FILE|windows.FILE_OPEN_REPARSE_POINT|windows.FILE_SYNCHRONOUS_IO_NONALERT)
		if err != nil {
			_ = windows.CloseHandle(cur)
			return 0, err
		}
		// Every path component reparse-validated while parent held (Deny component-swap TOCTOU).
		if err := refuseIfReparse(nfd, built); err != nil {
			_ = windows.CloseHandle(nfd)
			_ = windows.CloseHandle(cur)
			return 0, err
		}
		_ = windows.CloseHandle(cur)
		cur = nfd
	}
	// ACL cross-user isolation at session leaf only.
	if err := refuseNonUserACL(cur); err != nil {
		_ = windows.CloseHandle(cur)
		return 0, err
	}
	return cur, nil
}

// ensureDirRelativeWalk creates missing directory components relative to held
// parents. Reparse every component; ACL user-only at the session leaf only.
func ensureDirRelativeWalk(absDir string) (windows.Handle, error) {
	absDir = strings.ReplaceAll(absDir, `/`, `\`)
	if err := refuseDotDotComponents(absDir); err != nil {
		return 0, err
	}
	vol, parts, err := parseRootedWinParts(absDir)
	if err != nil {
		return 0, err
	}
	if len(parts) == 0 {
		return 0, pathRefuse(RefuseUnsafePath, "session at volume root")
	}
	access := uint32(windows.FILE_GENERIC_READ | windows.FILE_GENERIC_WRITE | windows.WRITE_DAC | windows.SYNCHRONIZE)
	cur, err := openVolumeRoot(vol)
	if err != nil {
		return 0, err
	}
	built := vol + `\`
	for _, part := range parts {
		label := built + part
		nfd, err := ntOpen(cur, part, access,
			windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
			windows.FILE_OPEN,
			windows.FILE_DIRECTORY_FILE|windows.FILE_OPEN_REPARSE_POINT|windows.FILE_SYNCHRONOUS_IO_NONALERT)
		if err != nil {
			if !isNotFoundNT(err) {
				_ = windows.CloseHandle(cur)
				return 0, pathRefuse(RefuseUnsafePath, err.Error())
			}
			// Atomic create-time user-only SD (Deny inherit-then-heal window).
			sd, sdErr := userOnlySecurityDescriptor()
			if sdErr != nil {
				_ = windows.CloseHandle(cur)
				return 0, sdErr
			}
			nfd, err = ntOpenSD(cur, part, access,
				windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
				windows.FILE_CREATE,
				windows.FILE_DIRECTORY_FILE|windows.FILE_OPEN_REPARSE_POINT|windows.FILE_SYNCHRONOUS_IO_NONALERT,
				sd)
			if err != nil {
				_ = windows.CloseHandle(cur)
				return 0, pathRefuse(RefuseUnsafePath, "mkdir: "+err.Error())
			}
		}
		// Every path component reparse-validated while parent held (Deny component-swap TOCTOU).
		if err := refuseIfReparse(nfd, label); err != nil {
			_ = windows.CloseHandle(nfd)
			_ = windows.CloseHandle(cur)
			return 0, err
		}
		_ = windows.CloseHandle(cur)
		cur = nfd
		built = label + `\`
	}
	// ACL cross-user isolation at session leaf (Deny heal-before-check).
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

func openRelativeFile(dir windows.Handle, base string, create bool, exclusive bool) (windows.Handle, error) {
	share := uint32(windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE)
	if exclusive {
		share = 0
	}
	disp := uint32(windows.FILE_OPEN)
	var sd *windows.SECURITY_DESCRIPTOR
	if create {
		disp = windows.FILE_OPEN_IF
		// SD applies only on create; ignored when opening an existing file.
		var err error
		sd, err = userOnlySecurityDescriptor()
		if err != nil {
			return 0, err
		}
	}
	access := uint32(windows.FILE_GENERIC_READ | windows.FILE_GENERIC_WRITE | windows.SYNCHRONIZE | windows.DELETE)
	h, err := ntOpenSD(dir, base, access, share, disp,
		windows.FILE_NON_DIRECTORY_FILE|windows.FILE_OPEN_REPARSE_POINT|windows.FILE_SYNCHRONOUS_IO_NONALERT, sd)
	if err != nil {
		if isSharingNT(err) {
			return 0, pathRefuse(RefuseBusy, "session lock held by another process")
		}
		return 0, err
	}
	if err := refuseIfReparse(h, base); err != nil {
		_ = windows.CloseHandle(h)
		return 0, err
	}
	// Existing FILE_OPEN_IF hits skip create-time SD — still refuse cross-user ACL
	// (Deny openRelativeFile returning a foreign-ACL file as success).
	if err := refuseNonUserACL(h); err != nil {
		_ = windows.CloseHandle(h)
		return 0, err
	}
	return h, nil
}
