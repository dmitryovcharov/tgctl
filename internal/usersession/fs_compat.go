package usersession

// WindowsFSDisposition classifies Windows session FS support from the Explicit
// test double and volume FS name. Machine-checkable accept/refuse — Deny
// treating docs/grep alone as platform-compat Must 4 proof.
func WindowsFSDisposition(doubleEnv, fsName string) (code, msg string, unsupported bool) {
	if doubleEnv == "unsupported" {
		return RefuseUnsupportedFS, "filesystem unsupported (test double)", true
	}
	if fsName != "" && fsName != "NTFS" {
		return RefuseUnsupportedFS, "filesystem unsupported: " + fsName, true
	}
	return "", "", false
}
