package newbot

import (
	"encoding/base64"
	"encoding/json"
	"strings"

	"tgctl/internal/secretsink"
)

// Request is the immutable create/resume input from CLI (raw args).
type Request struct {
	Name        string
	Username    string
	Sink        string
	OperationID string
}

// Prepared holds raw args + normalized resume identity after local validate.
type Prepared struct {
	RawArgs              map[string]string
	NameExact            string
	NormalizedUsername   string
	CanonicalSink        string
	ResumeKey            string
	OperationID          string // may be empty when caller omitted
}

// resumeKeyPayload is JSON-encoded for injective fingerprint (Deny delimiter injection).
// Name/User/Sink are base64 of Exact raw bytes — Deny json.Marshal string lossy
// UTF-8 replacement (U+FFFD) that would collide distinct argv byte sequences.
type resumeKeyPayload struct {
	Name string `json:"name"` // base64.RawStdEncoding of Exact name bytes
	User string `json:"user"` // base64.RawStdEncoding of normalized username bytes
	Sink string `json:"sink"` // base64.RawStdEncoding of canonical sink bytes
}

// Prepare validates username + sink, builds Exact name + normalized user + canonical
// sink plan and resume key. Name is never case-folded.
func Prepare(req Request) (Prepared, error) {
	name := req.Name // Exact bytes — Deny TrimSpace that would alter compare? Trim ends only for empty check.
	if strings.TrimSpace(name) == "" {
		return Prepared{}, refuse(CodeInvalidArgs, "name required")
	}
	// Keep Exact CLI name bytes (including internal spaces); only refuse all-whitespace.
	if err := ValidateUsername(req.Username); err != nil {
		return Prepared{}, err
	}
	kind, path, err := secretsink.Parse(req.Sink)
	if err != nil {
		code := secretsink.CodeOf(err)
		if code == "" {
			code = CodeSink
		}
		return Prepared{}, refuse(code, err.Error())
	}
	canon := kind
	if kind == secretsink.KindFile {
		res, err := secretsink.ResolvePath(path)
		if err != nil {
			return Prepared{}, refuse(secretsink.CodeOf(err), err.Error())
		}
		canon = secretsink.FilePrefix + res.AbsFile
	}
	normUser := NormalizeUsername(req.Username)
	key, err := encodeResumeKey(name, normUser, canon)
	if err != nil {
		return Prepared{}, err
	}
	raw := map[string]string{
		"name":     name,
		"username": req.Username,
		"sink":     req.Sink,
	}
	p := Prepared{
		RawArgs:            raw,
		NameExact:          name,
		NormalizedUsername: normUser,
		CanonicalSink:      canon,
		ResumeKey:          key,
	}
	// Empty flag → omit id (assign on live create). Non-empty Must Exact-match
	// OperationIDPattern — Deny TrimSpace coerce of " op " / whitespace-only.
	if req.OperationID != "" {
		if err := ValidateOperationID(req.OperationID); err != nil {
			return Prepared{}, err
		}
		p.OperationID = req.OperationID
	}
	return p, nil
}

func encodeResumeKey(nameExact, normUser, canonSink string) (string, error) {
	b64 := base64.RawStdEncoding.EncodeToString
	b, err := json.Marshal(resumeKeyPayload{
		Name: b64([]byte(nameExact)),
		User: b64([]byte(normUser)),
		Sink: b64([]byte(canonSink)),
	})
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// RawArgsMatch reports Exact raw arg equality for resume (name Exact bytes).
func RawArgsMatch(stored, got map[string]string) bool {
	if stored["name"] != got["name"] {
		return false
	}
	if stored["username"] != got["username"] {
		return false
	}
	if stored["sink"] != got["sink"] {
		return false
	}
	return true
}
