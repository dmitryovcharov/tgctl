package secretsink

// WindowsFSDisposition classifies Windows file-sink FS support from the
// Explicit test double and volume FS name. Machine-checkable accept/refuse —
// Deny treating docs/grep alone as Must 4 proof.
//
// empty fsName + no unsupported double → accept (caller still reads the volume).
func WindowsFSDisposition(doubleEnv, fsName string) (code, msg string, unsupported bool) {
	if doubleEnv == "unsupported" {
		return CodePlatformUnsupported, "filesystem unsupported (test double)", true
	}
	if fsName != "" && fsName != "NTFS" {
		return CodePlatformUnsupported, "file sink requires NTFS", true
	}
	return "", "", false
}
