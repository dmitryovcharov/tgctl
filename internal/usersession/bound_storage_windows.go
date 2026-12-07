//go:build windows

package usersession

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"unsafe"

	"github.com/gotd/td/session"
	"golang.org/x/sys/windows"
)

// BoundStorage is session.Storage bound to a held directory handle.
// All file ops are relative (NtCreateFile RootDirectory) — Deny pathname-only gates.
type BoundStorage struct {
	dir   windows.Handle
	base  string
	owned bool
}

// OpenBoundStorage opens AbsDir via handle-relative walk and returns storage bound
// to that handle. Caller Must Close.
func OpenBoundStorage(r Resolved) (*BoundStorage, error) {
	dir, err := openDirRelativeWalk(r.AbsDir)
	if err != nil {
		if CodeOf(err) != "" {
			return nil, err
		}
		if isNotFoundNT(err) {
			return nil, pathRefuse(RefuseUnsafePath, "session dir missing")
		}
		return nil, pathRefuse(RefuseUnsafePath, err.Error())
	}
	if err := refuseNTFSHandle(dir); err != nil {
		_ = windows.CloseHandle(dir)
		return nil, err
	}
	return &BoundStorage{dir: dir, base: r.Base, owned: true}, nil
}

func (s *BoundStorage) Close() error {
	if s == nil || !s.owned || s.dir == 0 {
		return nil
	}
	err := windows.CloseHandle(s.dir)
	s.dir = 0
	s.owned = false
	return err
}

func (s *BoundStorage) LoadSession(context.Context) ([]byte, error) {
	h, err := openRelativeFile(s.dir, s.base, false, false)
	if err != nil {
		if isNotFoundNT(err) {
			return nil, session.ErrNotFound
		}
		if CodeOf(err) != "" {
			return nil, err
		}
		return nil, pathRefuse(RefuseUnsafePath, err.Error())
	}
	defer windows.CloseHandle(h)
	// Existing session with cross-user ACL → Exact refuse (Deny silent use).
	if err := refuseNonUserACL(h); err != nil {
		return nil, err
	}
	return readAllHandle(h)
}

func freshSessionTemp(base string) (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", pathRefuse(RefuseUnsafePath, "entropy for session temp failed")
	}
	// Unique basename — Deny fixed FILE_CREATE temp blocking retry after crash.
	return ".tgctl-session-tmp-" + base + "-" + hex.EncodeToString(b[:]), nil
}

func (s *BoundStorage) StoreSession(_ context.Context, data []byte) error {
	// Open+validate existing dest by handle first (Deny rename-replace re-resolving
	// an attacker-substituted basename after ACL check).
	var old windows.Handle
	hasOld := false
	hOld, err := openRelativeFile(s.dir, s.base, false, false)
	if err != nil {
		if !isNotFoundNT(err) {
			if CodeOf(err) != "" {
				return err
			}
			return pathRefuse(RefuseUnsafePath, err.Error())
		}
	} else {
		old = hOld
		hasOld = true
		defer func() {
			if old != 0 {
				_ = windows.CloseHandle(old)
			}
		}()
		// Refuse cross-user ACL before any heal/replace (Deny heal-by-overwrite).
		if err := refuseNonUserACL(old); err != nil {
			return err
		}
	}

	tmp, err := freshSessionTemp(s.base)
	if err != nil {
		return err
	}
	sd, err := userOnlySecurityDescriptor()
	if err != nil {
		return err
	}
	h, err := ntOpenSD(s.dir, tmp,
		windows.FILE_GENERIC_READ|windows.FILE_GENERIC_WRITE|windows.DELETE|windows.SYNCHRONIZE,
		0,
		windows.FILE_CREATE,
		windows.FILE_NON_DIRECTORY_FILE|windows.FILE_OPEN_REPARSE_POINT|windows.FILE_SYNCHRONOUS_IO_NONALERT,
		sd)
	if err != nil {
		return pathRefuse(RefuseUnsafePath, "create session temp: "+err.Error())
	}
	cleanup := true
	retainTemp := false
	defer func() {
		if cleanup {
			if !retainTemp {
				_ = deleteOnClose(h)
			}
			_ = windows.CloseHandle(h)
		}
	}()
	if err := writeAllHandle(h, data); err != nil {
		return err
	}
	if err := windows.FlushFileBuffers(h); err != nil {
		return pathRefuse(RefuseUnsafePath, "FlushFileBuffers session temp: "+err.Error())
	}

	destRemoved := false
	if hasOld {
		// Remove the validated inode via held handle, then publish with no-replace.
		// Deny FILE_RENAME_REPLACE_IF_EXISTS on a re-resolved basename (TOCTOU).
		// Any step failure → Deny success (Deny ignoring disposition-delete errors).
		if err := deleteOnClose(old); err != nil {
			return pathRefuse(RefuseUnsafePath, "session dest delete disposition failed: "+err.Error())
		}
		if err := windows.CloseHandle(old); err != nil {
			old = 0
			return pathRefuse(RefuseUnsafePath, "session dest close-after-delete failed: "+err.Error())
		}
		old = 0
		hasOld = false
		// Prove absence on the held dir before no-replace publish
		// (Deny proceeding while an existing destination may still be present).
		if hProbe, perr := openRelativeFile(s.dir, s.base, false, false); perr == nil {
			_ = windows.CloseHandle(hProbe)
			return pathRefuse(RefuseUnsafePath, "session dest still present after delete; Deny publish")
		} else if !isNotFoundNT(perr) {
			if CodeOf(perr) != "" {
				return perr
			}
			return pathRefuse(RefuseUnsafePath, "session dest post-delete probe: "+perr.Error())
		}
		destRemoved = true
	}
	// No-replace publish: attacker recreate of dest → collision Exact refuse.
	if err := renameNoReplaceOrReplace(h, s.dir, s.base, false); err != nil {
		if destRemoved {
			// Dest already removed — retain durable temp for recovery/retry.
			retainTemp = true
		}
		if isCollisionNT(err) {
			return pathRefuse(RefuseUnsafePath, "session dest collision; Deny overwrite of unvalidated entry")
		}
		return pathRefuse(RefuseUnsafePath, "session rename: "+err.Error())
	}
	cleanup = false
	_ = windows.CloseHandle(h)
	return nil
}

func (s *BoundStorage) EnsureMode0600At() error {
	h, err := openRelativeFile(s.dir, s.base, false, false)
	if err != nil {
		if CodeOf(err) != "" {
			return err
		}
		return pathRefuse(RefuseUnsafePath, err.Error())
	}
	defer windows.CloseHandle(h)
	// Refuse cross-user ACL before any mutation (Deny heal-before-check).
	if err := refuseNonUserACL(h); err != nil {
		return err
	}
	return applyUserOnlyACL(h)
}

func readAllHandle(h windows.Handle) ([]byte, error) {
	var fi windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &fi); err != nil {
		return nil, pathRefuse(RefuseUnsafePath, err.Error())
	}
	size := int64(fi.FileSizeHigh)<<32 | int64(fi.FileSizeLow)
	if size == 0 {
		return nil, nil
	}
	buf := make([]byte, size)
	var done uint32
	off := int64(0)
	for off < size {
		var n uint32
		err := windows.ReadFile(h, buf[off:], &n, nil)
		if err != nil && err != windows.ERROR_IO_PENDING {
			if n == 0 {
				return nil, pathRefuse(RefuseUnsafePath, err.Error())
			}
		}
		if n == 0 {
			break
		}
		off += int64(n)
		done += n
	}
	_ = done
	return buf[:off], nil
}

func writeAllHandle(h windows.Handle, data []byte) error {
	for len(data) > 0 {
		var n uint32
		if err := windows.WriteFile(h, data, &n, nil); err != nil {
			return pathRefuse(RefuseUnsafePath, err.Error())
		}
		if n == 0 {
			return pathRefuse(RefuseUnsafePath, "short write")
		}
		data = data[n:]
	}
	return nil
}

type fileRenameInformation struct {
	ReplaceIfExists uint32
	RootDirectory   windows.Handle
	FileNameLength  uint32
	FileName        [1]uint16
}

func renameNoReplaceOrReplace(h, dir windows.Handle, newName string, replace bool) error {
	nameUTF16, err := windows.UTF16FromString(newName)
	if err != nil {
		return err
	}
	fileNameLen := len(nameUTF16)*2 - 2
	var dummy fileRenameInformation
	bufferSize := int(unsafe.Offsetof(dummy.FileName)) + fileNameLen
	buffer := make([]byte, bufferSize)
	info := (*fileRenameInformation)(unsafe.Pointer(&buffer[0]))
	if replace {
		info.ReplaceIfExists = windows.FILE_RENAME_REPLACE_IF_EXISTS
	} else {
		info.ReplaceIfExists = 0
	}
	info.RootDirectory = dir // held session dir — Deny unbound basename rename
	info.FileNameLength = uint32(fileNameLen)
	copy((*[windows.MAX_LONG_PATH]uint16)(unsafe.Pointer(&info.FileName[0]))[:fileNameLen/2:fileNameLen/2], nameUTF16)
	var iosb windows.IO_STATUS_BLOCK
	return windows.NtSetInformationFile(h, &iosb, &buffer[0], uint32(bufferSize), windows.FileRenameInformation)
}

func deleteOnClose(h windows.Handle) error {
	// Mark delete-on-close via disposition. Callers that gate publish Must
	// check the error (Deny always-nil swallowing NtSetInformationFile failure).
	// Cleanup paths May still ignore the returned error after a primary failure.
	var iosb windows.IO_STATUS_BLOCK
	var disp uint32 = 1 // FileDispositionInformation DeleteFile=true
	if err := windows.NtSetInformationFile(h, &iosb, (*byte)(unsafe.Pointer(&disp)), 4, windows.FileDispositionInformation); err != nil {
		return err
	}
	return nil
}

var _ session.Storage = (*BoundStorage)(nil)
var _ io.Closer = (*BoundStorage)(nil)
