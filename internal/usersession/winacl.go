//go:build windows

package usersession

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

func windowsFSTestDouble() string {
	return os.Getenv("TGCTL_WINDOWS_FS_DOUBLE")
}

func currentUserSID() (*windows.SID, error) {
	tok, err := windows.OpenCurrentProcessToken()
	if err != nil {
		return nil, pathRefuse(RefuseUnsafePath, err.Error())
	}
	defer tok.Close()
	tokUser, err := tok.GetTokenUser()
	if err != nil {
		return nil, pathRefuse(RefuseUnsafePath, err.Error())
	}
	return tokUser.User.Sid, nil
}

// userOnlySecurityDescriptor builds a self-relative SD with a protected
// user-only DACL for atomic create (Deny inherit-then-heal window).
func userOnlySecurityDescriptor() (*windows.SECURITY_DESCRIPTOR, error) {
	sid, err := currentUserSID()
	if err != nil {
		return nil, err
	}
	ea := []windows.EXPLICIT_ACCESS{{
		AccessPermissions: windows.GENERIC_ALL,
		AccessMode:        windows.SET_ACCESS,
		Inheritance:       windows.NO_INHERITANCE,
		Trustee: windows.TRUSTEE{
			TrusteeForm:  windows.TRUSTEE_IS_SID,
			TrusteeType:  windows.TRUSTEE_IS_USER,
			TrusteeValue: windows.TrusteeValueFromSID(sid),
		},
	}}
	acl, err := windows.ACLFromEntries(ea, nil)
	if err != nil {
		return nil, pathRefuse(RefuseACL, err.Error())
	}
	absolute, err := windows.NewSecurityDescriptor()
	if err != nil {
		return nil, pathRefuse(RefuseACL, err.Error())
	}
	if err := absolute.SetOwner(sid, false); err != nil {
		return nil, pathRefuse(RefuseACL, err.Error())
	}
	if err := absolute.SetDACL(acl, true, false); err != nil {
		return nil, pathRefuse(RefuseACL, err.Error())
	}
	if err := absolute.SetControl(windows.SE_DACL_PROTECTED, windows.SE_DACL_PROTECTED); err != nil {
		return nil, pathRefuse(RefuseACL, err.Error())
	}
	rel, err := absolute.ToSelfRelative()
	if err != nil {
		return nil, pathRefuse(RefuseACL, err.Error())
	}
	return rel, nil
}

// applyUserOnlyACL sets a DACL granting GENERIC_ALL only to the current user SID
// (cross-user isolation). Does not claim same-SID malware isolation.
func applyUserOnlyACL(h windows.Handle) error {
	sid, err := currentUserSID()
	if err != nil {
		return err
	}
	ea := []windows.EXPLICIT_ACCESS{{
		AccessPermissions: windows.GENERIC_ALL,
		AccessMode:        windows.SET_ACCESS,
		Inheritance:       windows.NO_INHERITANCE,
		Trustee: windows.TRUSTEE{
			TrusteeForm:  windows.TRUSTEE_IS_SID,
			TrusteeType:  windows.TRUSTEE_IS_USER,
			TrusteeValue: windows.TrusteeValueFromSID(sid),
		},
	}}
	acl, err := windows.ACLFromEntries(ea, nil)
	if err != nil {
		return pathRefuse(RefuseACL, err.Error())
	}
	if err := windows.SetSecurityInfo(h, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil, nil, acl, nil); err != nil {
		return pathRefuse(RefuseACL, err.Error())
	}
	return nil
}

func aclSIDAllowed(aceSID, self *windows.SID) bool {
	if aceSID.Equals(self) {
		return true
	}
	// Privileged SIDs only (Must Explicitly does not claim Admin/SYSTEM isolation).
	// Deny allowlisting CREATOR OWNER: inheritable CREATOR OWNER ACEs resolve to
	// the creating user's SID on children — a foreign-user grant channel.
	for _, well := range []string{
		"S-1-5-18",     // LOCAL SYSTEM
		"S-1-5-32-544", // BUILTIN\Administrators
	} {
		ws, err := windows.StringToSid(well)
		if err != nil {
			continue
		}
		if aceSID.Equals(ws) {
			return true
		}
	}
	return false
}

// WinNT AceType values not exported by golang.org/x/sys/windows.
const (
	accessAllowedObjectACEType         = 5  // ACCESS_ALLOWED_OBJECT_ACE_TYPE
	accessAllowedCallbackACEType       = 9  // ACCESS_ALLOWED_CALLBACK_ACE_TYPE
	accessAllowedCallbackObjectACEType = 11 // ACCESS_ALLOWED_CALLBACK_OBJECT_ACE_TYPE
	aceObjectTypePresent               = 0x1
	aceInheritedObjectTypePresent      = 0x2
)

func isAccessAllowACE(t uint8) bool {
	switch t {
	case windows.ACCESS_ALLOWED_ACE_TYPE,
		accessAllowedObjectACEType,
		accessAllowedCallbackACEType,
		accessAllowedCallbackObjectACEType:
		return true
	default:
		return false
	}
}

func isIgnorableNonAllowACE(t uint8) bool {
	switch t {
	case windows.ACCESS_DENIED_ACE_TYPE,
		2, 3, // SYSTEM_AUDIT / SYSTEM_ALARM
		6, 7, 8, // DENIED/AUDIT/ALARM object
		10, 12, // DENIED callback / callback-object
		13, 14, 15, 16, // audit/alarm callback variants
		17: // SYSTEM_MANDATORY_LABEL
		return true
	default:
		return false
	}
}

// sidFromAllowACE extracts the trustee SID from any access-allowing ACE type
// (Deny skipping OBJECT/CALLBACK allow ACEs — they also grant access).
func sidFromAllowACE(ace *windows.ACCESS_ALLOWED_ACE) (*windows.SID, error) {
	if ace == nil {
		return nil, pathRefuse(RefuseACL, "nil ACE")
	}
	size := uintptr(ace.Header.AceSize)
	base := unsafe.Pointer(ace)
	switch ace.Header.AceType {
	case windows.ACCESS_ALLOWED_ACE_TYPE, accessAllowedCallbackACEType:
		if size < 8+4 {
			return nil, pathRefuse(RefuseACL, "allow ACE too small")
		}
		return (*windows.SID)(unsafe.Pointer(&ace.SidStart)), nil
	case accessAllowedObjectACEType, accessAllowedCallbackObjectACEType:
		if size < 12 {
			return nil, pathRefuse(RefuseACL, "object allow ACE too small")
		}
		flags := *(*uint32)(unsafe.Add(base, 8))
		off := uintptr(12)
		if flags&aceObjectTypePresent != 0 {
			off += 16
		}
		if flags&aceInheritedObjectTypePresent != 0 {
			off += 16
		}
		if size < off+4 {
			return nil, pathRefuse(RefuseACL, "object allow ACE SID truncated")
		}
		return (*windows.SID)(unsafe.Add(base, off)), nil
	default:
		return nil, pathRefuse(RefuseACL, "unsupported allow ACE type")
	}
}

// refuseNonUserACL refuses access-allowing ACEs for other unprivileged principals
// (Everyone / Authenticated Users / BUILTIN\Users / foreign user SIDs / CREATOR
// OWNER), including OBJECT and CALLBACK allow ACE types. Also refuses a foreign
// unprivileged owner (implicit WRITE_DAC unless OWNER RIGHTS — Deny DACL-only
// checks that miss owner rewrite). SYSTEM/Administrators May remain. No
// per-handle principal exemptions (Deny volume-root Users exceptions).
func refuseNonUserACL(h windows.Handle) error {
	sid, err := currentUserSID()
	if err != nil {
		return err
	}
	sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return pathRefuse(RefuseACL, err.Error())
	}
	owner, _, err := sd.Owner()
	if err != nil {
		return pathRefuse(RefuseACL, "owner: "+err.Error())
	}
	if owner == nil {
		return pathRefuse(RefuseACL, "missing owner SID")
	}
	// Foreign unprivileged owner retains implicit WRITE_DAC → can rewrite DACL.
	if !aclSIDAllowed(owner, sid) {
		return pathRefuse(RefuseACL, "foreign owner retains implicit WRITE_DAC")
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return pathRefuse(RefuseACL, err.Error())
	}
	if dacl == nil {
		return pathRefuse(RefuseACL, "NULL DACL grants everyone")
	}
	everyone, _ := windows.StringToSid("S-1-1-0")
	authUsers, _ := windows.StringToSid("S-1-5-11")
	for i := uint16(0); i < dacl.AceCount; i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, uint32(i), &ace); err != nil {
			return pathRefuse(RefuseACL, err.Error())
		}
		if ace == nil {
			return pathRefuse(RefuseACL, "nil ACE")
		}
		t := ace.Header.AceType
		if isIgnorableNonAllowACE(t) {
			continue
		}
		if !isAccessAllowACE(t) {
			return pathRefuse(RefuseACL, "unsupported ACE type")
		}
		aceSID, err := sidFromAllowACE(ace)
		if err != nil {
			return err
		}
		if everyone != nil && aceSID.Equals(everyone) {
			return pathRefuse(RefuseACL, "ACL grants Everyone")
		}
		if authUsers != nil && aceSID.Equals(authUsers) {
			return pathRefuse(RefuseACL, "ACL grants Authenticated Users")
		}
		if !aclSIDAllowed(aceSID, sid) {
			return pathRefuse(RefuseACL, "ACL grants access beyond current user SID")
		}
	}
	return nil
}

// refuseNTFSHandle checks NTFS on a held directory/file handle.
// TGCTL_WINDOWS_FS_DOUBLE=unsupported forces Exact unsupported for tests.
func refuseNTFSHandle(h windows.Handle) error {
	if windowsFSTestDouble() == "unsupported" {
		return pathRefuse(RefuseUnsupportedFS, "filesystem unsupported (test double)")
	}
	var fsName [64]uint16
	if err := windows.GetVolumeInformationByHandle(h, nil, 0, nil, nil, nil, &fsName[0], uint32(len(fsName))); err != nil {
		return pathRefuse(RefuseUnsafePath, "GetVolumeInformationByHandle: "+err.Error())
	}
	name := windows.UTF16ToString(fsName[:])
	if name != "NTFS" {
		return pathRefuse(RefuseUnsupportedFS, "filesystem unsupported: "+name)
	}
	return nil
}
