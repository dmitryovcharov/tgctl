package dialogue

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"sync"
)

// AccountRandomIDs is the durable per-account random_id uniqueness SSOT.
// random_id Must be unique across intents (not merely across operations).
type AccountRandomIDs struct {
	mu   sync.Mutex
	path string
	used map[int64]string // random_id → intent Fingerprint
}

// OpenAccountRandomIDs loads or creates a 0600 registry beside the session/journal.
// Existing file with missing/null/duplicate/non-canonical keys → refuse.
func OpenAccountRandomIDs(path string) (*AccountRandomIDs, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return nil, err
	}
	_ = os.Chmod(dir, dirMode)
	a := &AccountRandomIDs{path: path, used: map[int64]string{}}
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		if err := a.persistMapLocked(a.used); err != nil {
			return nil, err
		}
		return a, nil
	} else if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	used, err := parseRandomIDUsed(raw)
	if err != nil {
		return nil, err
	}
	a.used = used
	return a, nil
}

func parseRandomIDUsed(raw []byte) (map[int64]string, error) {
	trim := bytes.TrimSpace(raw)
	if len(trim) == 0 || bytes.Equal(trim, []byte("null")) {
		return nil, refuse(CodeTorn, "random_id registry corrupt")
	}
	obj, err := decodeObjectNoDupKeys(trim)
	if err != nil {
		return nil, err
	}
	usedRaw, ok := obj["used"]
	if !ok {
		return nil, refuse(CodeTorn, "random_id registry missing used")
	}
	if bytes.Equal(bytes.TrimSpace(usedRaw), []byte("null")) {
		return nil, refuse(CodeTorn, "random_id registry used null")
	}
	usedObj, err := decodeObjectNoDupKeys(usedRaw)
	if err != nil {
		return nil, refuse(CodeTorn, "random_id registry corrupt used")
	}
	out := make(map[int64]string, len(usedObj))
	for k, valRaw := range usedObj {
		id, err := strconv.ParseInt(k, 10, 64)
		if err != nil || strconv.FormatInt(id, 10) != k {
			return nil, refuse(CodeTorn, "random_id registry noncanonical key")
		}
		if _, exists := out[id]; exists {
			return nil, refuse(CodeTorn, "random_id registry duplicate id")
		}
		var fp string
		if err := json.Unmarshal(valRaw, &fp); err != nil {
			return nil, refuse(CodeTorn, "random_id registry corrupt fingerprint")
		}
		out[id] = fp
	}
	return out, nil
}

// decodeObjectNoDupKeys parses one JSON object and refuses duplicate keys.
func decodeObjectNoDupKeys(raw []byte) (map[string]json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(bytes.TrimSpace(raw)))
	dec.UseNumber()
	t, err := dec.Token()
	if err != nil {
		return nil, refuse(CodeTorn, "random_id registry corrupt")
	}
	delim, ok := t.(json.Delim)
	if !ok || delim != '{' {
		return nil, refuse(CodeTorn, "random_id registry corrupt")
	}
	seen := map[string]struct{}{}
	out := map[string]json.RawMessage{}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil, refuse(CodeTorn, "random_id registry corrupt")
		}
		key, ok := kt.(string)
		if !ok {
			return nil, refuse(CodeTorn, "random_id registry corrupt key")
		}
		if _, dup := seen[key]; dup {
			return nil, refuse(CodeTorn, "random_id registry duplicate key")
		}
		seen[key] = struct{}{}
		var val json.RawMessage
		if err := dec.Decode(&val); err != nil {
			return nil, refuse(CodeTorn, "random_id registry corrupt value")
		}
		out[key] = val
	}
	t, err = dec.Token()
	if err != nil {
		return nil, refuse(CodeTorn, "random_id registry corrupt")
	}
	if d, ok := t.(json.Delim); !ok || d != '}' {
		return nil, refuse(CodeTorn, "random_id registry corrupt")
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, refuse(CodeTorn, "random_id registry trailing junk")
	}
	return out, nil
}

// Reserve pins random_id to Exact intent fingerprint.
// Idempotent Only for the identical intent; any other intent → collision.
func (a *AccountRandomIDs) Reserve(intent SendIntent) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if intent.RandomID == 0 {
		return refuse(CodeRandomIDReuse, "random_id required")
	}
	if intent.OperationID == "" || intent.Step == "" {
		return refuse(CodeUnfinished, "operation_id and step required")
	}
	fp := intent.Fingerprint()
	if fp == "" {
		return refuse(CodeTorn, "intent fingerprint unavailable")
	}
	if prev, ok := a.used[intent.RandomID]; ok {
		if prev != fp {
			return refuse(CodeRandomIDCollision, "random_id already used by another intent")
		}
		return nil
	}
	next := make(map[int64]string, len(a.used)+1)
	for k, v := range a.used {
		next[k] = v
	}
	next[intent.RandomID] = fp
	if err := a.persistMapLocked(next); err != nil {
		// Rename may have succeeded before sync failure — reload disk so
		// in-memory SSOT cannot diverge and allow a colliding Reserve.
		if loaded, lerr := loadUsedFile(a.path); lerr == nil {
			a.used = loaded
		}
		return err
	}
	a.used = next
	return nil
}

func loadUsedFile(path string) (map[int64]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseRandomIDUsed(raw)
}

func (a *AccountRandomIDs) persistMapLocked(used map[int64]string) error {
	disk := make(map[string]string, len(used))
	for id, fp := range used {
		disk[strconv.FormatInt(id, 10)] = fp
	}
	// Keep key order stable enough via json map encode; keys are canonical decimals.
	payload := struct {
		Used map[string]string `json:"used"`
	}{Used: disk}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	tmp := a.path + ".tmp"
	if err := os.WriteFile(tmp, raw, fileMode); err != nil {
		return err
	}
	tf, err := os.OpenFile(tmp, os.O_RDWR, fileMode)
	if err != nil {
		return err
	}
	if err := syncFile(tf); err != nil {
		_ = tf.Close()
		return err
	}
	_ = tf.Close()
	if err := os.Rename(tmp, a.path); err != nil {
		return err
	}
	f, err := os.OpenFile(a.path, os.O_RDWR, fileMode)
	if err != nil {
		return err
	}
	defer f.Close()
	_ = f.Chmod(fileMode)
	if err := syncFile(f); err != nil {
		return err
	}
	return syncDir(filepath.Dir(a.path))
}
