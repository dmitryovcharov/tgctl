package newbot

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"tgctl/internal/dialogue"
)

// DefaultOpsRoot is the durable operations registry under process CWD
// (alongside Closed `.tgctl/session.json`).
const DefaultOpsRoot = ".tgctl/ops"

// DirStore lists operation journal tips from opsRoot/<operation_id>/journal.ndjson.
// Read-only List — create/persist goes through CreateSession / dialogue.Create.
type DirStore struct {
	Root string
}

// OpsRootAbs resolves DefaultOpsRoot (or override) against cwd.
func OpsRootAbs(cwd, override string) (string, error) {
	root := strings.TrimSpace(override)
	if root == "" {
		root = DefaultOpsRoot
	}
	if filepath.IsAbs(root) {
		return filepath.Clean(root), nil
	}
	if strings.TrimSpace(cwd) == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", refuse(CodeInvalidArgs, "cannot resolve cwd for ops root")
		}
		cwd = wd
	}
	return filepath.Clean(filepath.Join(cwd, root)), nil
}

// OpenDirStore returns a Store rooted at abs ops directory (may not exist yet).
func OpenDirStore(absRoot string) *DirStore {
	return &DirStore{Root: absRoot}
}

// List scans child directories for journal tips. Missing root → empty (not an error).
func (d *DirStore) List() ([]TipMeta, error) {
	if d == nil || strings.TrimSpace(d.Root) == "" {
		return nil, refuse(CodeInvalidArgs, "ops root required")
	}
	entries, err := os.ReadDir(d.Root)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []TipMeta
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		opID := e.Name()
		if err := ValidateOperationID(opID); err != nil {
			// Skip non-id dirents (Deny treating junk as ops).
			continue
		}
		jp, _ := JournalPaths(d.Root, opID)
		j, err := dialogue.OpenJournal(jp)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			// Unreadable / torn / mode → surface (fail-closed for resume SSOT).
			return nil, err
		}
		tip := j.Tip()
		raw := tip.RawArgs
		if raw == nil {
			raw = map[string]string{}
		}
		out = append(out, TipMeta{
			OperationID: tip.OperationID,
			State:       tip.State,
			RawArgs:     copyStringMap(raw),
			ResumeKey:   tip.ResumeKey,
			Sink:        tip.Sink,
		})
	}
	return out, nil
}

func copyStringMap(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
