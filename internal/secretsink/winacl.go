//go:build windows

package secretsink

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

func currentUserSID() (*windows.SID, error) {
	tok, err := windows.OpenCurrentProcessToken()
	if err != nil {
		return nil, refuse(CodePathUnsafe, err.Error())
	}
	defer tok.Close()
	tokUser, err := tok.GetTokenUser()
	if err != nil {
		return nil, refuse(CodePathUnsafe, err.Error())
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
		return nil, refuse(CodeACLDenied, err.Error())
	}
	absolute, err := windows.NewSecurityDescriptor()
	if err != nil {
		return nil, refuse(CodeACLDenied, err.Error())
	}
	if err := absolute.SetOwner(sid, false); err != nil {
		return nil, refuse(CodeACLDenied, err.Error())
	}
	if err := absolute.SetDACL(acl, true, false); err != nil {
		return nil, refuse(CodeACLDenied, err.Error())
	}
	if err := absolute.SetControl(windows.SE_DACL_PROTECTED, windows.SE_DACL_PROTECTED); err != nil {
		return nil, refuse(CodeACLDenied, err.Error())
	}
	rel, err := absolute.ToSelfRelative()
	if err != nil {
		return nil, refuse(CodeACLDenied, err.Error())
	}
	return rel, nil
}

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
		return refuse(CodeACLDenied, err.Error())
	}
	if err := windows.SetSecurityInfo(h, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil, nil, acl, nil); err != nil {
		return refuse(CodeACLDenied, err.Error())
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
		return nil, refuse(CodeACLDenied, "nil ACE")
	}
	size := uintptr(ace.Header.AceSize)
	base := unsafe.Pointer(ace)
	switch ace.Header.AceType {
	case windows.ACCESS_ALLOWED_ACE_TYPE, accessAllowedCallbackACEType:
		// Header(4)+Mask(4)+SidStart… — callback payload follows the SID.
		if size < 8+4 {
			return nil, refuse(CodeACLDenied, "allow ACE too small")
		}
		return (*windows.SID)(unsafe.Pointer(&ace.SidStart)), nil
	case accessAllowedObjectACEType, accessAllowedCallbackObjectACEType:
		// Header(4)+Mask(4)+Flags(4)[+Object GUID][+Inherited GUID]+SidStart…
		if size < 12 {
			return nil, refuse(CodeACLDenied, "object allow ACE too small")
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
			return nil, refuse(CodeACLDenied, "object allow ACE SID truncated")
		}
		return (*windows.SID)(unsafe.Add(base, off)), nil
	default:
		return nil, refuse(CodeACLDenied, "unsupported allow ACE type")
	}
}

// refuseNonUserACL refuses access-allowing ACEs for other unprivileged principals
// (Everyone / Authenticated Users / BUILTIN\Users / foreign user SIDs / CREATOR
// OWNER), including OBJECT and CALLBACK allow ACE types. Also refuses a foreign
// unprivileged owner (implicit WRITE_DAC unless OWNER RIGHTS — Deny DACL-only
// checks that miss owner rewrite). Cross-user isolation only — no per-handle
// principal exemptions (Deny volume-root Users exceptions).
func refuseNonUserACL(h windows.Handle) error {
	sid, err := currentUserSID()
	if err != nil {
		return err
	}
	sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return refuse(CodeACLDenied, err.Error())
	}
	owner, _, err := sd.Owner()
	if err != nil {
		return refuse(CodeACLDenied, "owner: "+err.Error())
	}
	if owner == nil {
		return refuse(CodeACLDenied, "missing owner SID")
	}
	// Foreign unprivileged owner retains implicit WRITE_DAC → can rewrite DACL.
	if !aclSIDAllowed(owner, sid) {
		return refuse(CodeACLDenied, "foreign owner retains implicit WRITE_DAC")
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return refuse(CodeACLDenied, err.Error())
	}
	if dacl == nil {
		return refuse(CodeACLDenied, "NULL DACL grants everyone")
	}
	everyone, _ := windows.StringToSid("S-1-1-0")
	authUsers, _ := windows.StringToSid("S-1-5-11")
	for i := uint16(0); i < dacl.AceCount; i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, uint32(i), &ace); err != nil {
			return refuse(CodeACLDenied, err.Error())
		}
		if ace == nil {
			return refuse(CodeACLDenied, "nil ACE")
		}
		t := ace.Header.AceType
		if isIgnorableNonAllowACE(t) {
			continue
		}
		if !isAccessAllowACE(t) {
			// Fail closed: unknown AceType may grant access if skipped.
			return refuse(CodeACLDenied, "unsupported ACE type")
		}
		aceSID, err := sidFromAllowACE(ace)
		if err != nil {
			return err
		}
		if everyone != nil && aceSID.Equals(everyone) {
			return refuse(CodeACLDenied, "ACL grants Everyone")
		}
		if authUsers != nil && aceSID.Equals(authUsers) {
			return refuse(CodeACLDenied, "ACL grants Authenticated Users")
		}
		if !aclSIDAllowed(aceSID, sid) {
			return refuse(CodeACLDenied, "ACL grants access beyond current user SID")
		}
	}
	return nil
}
