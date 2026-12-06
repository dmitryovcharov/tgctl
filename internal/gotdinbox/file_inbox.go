package gotdinbox

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// FileInbox is a process-local durable inbox (JSON file). Survives process
// restart within the same path — required for crash/redelivery spike proof.
// Not a multi-process lock; product storage lands later.
type FileInbox struct {
	path string
	mu   sync.Mutex
}

type fileInboxDisk struct {
	ByKey map[string]fileRec `json:"by_key"`
	Order []string           `json:"order"`
}

type fileRec struct {
	Payload []byte `json:"payload"`
	Done    bool   `json:"done"`
}

// NewFileInbox opens or creates an inbox at path.
func NewFileInbox(path string) (*FileInbox, error) {
	if path == "" {
		return nil, errors.New("empty_inbox_path")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	f := &FileInbox{path: path}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		if err := f.save(fileInboxDisk{ByKey: map[string]fileRec{}}); err != nil {
			return nil, err
		}
	}
	return f, nil
}

func (f *FileInbox) load() (fileInboxDisk, error) {
	raw, err := os.ReadFile(f.path)
	if err != nil {
		return fileInboxDisk{}, err
	}
	var d fileInboxDisk
	if err := json.Unmarshal(raw, &d); err != nil {
		return fileInboxDisk{}, err
	}
	if d.ByKey == nil {
		d.ByKey = map[string]fileRec{}
	}
	return d, nil
}

func (f *FileInbox) save(d fileInboxDisk) error {
	raw, err := json.Marshal(d)
	if err != nil {
		return err
	}
	tmp := f.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, f.path)
}

// Append implements Inbox.
func (f *FileInbox) Append(key UpdateKey, payload []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if key == "" {
		return errors.New("empty_update_key")
	}
	d, err := f.load()
	if err != nil {
		return err
	}
	ks := string(key)
	if prev, ok := d.ByKey[ks]; ok {
		if string(prev.Payload) == string(payload) {
			return nil
		}
		return ErrDuplicate
	}
	d.ByKey[ks] = fileRec{Payload: append([]byte(nil), payload...), Done: false}
	d.Order = append(d.Order, ks)
	return f.save(d)
}

// Get implements Inbox.
func (f *FileInbox) Get(key UpdateKey) (Record, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	d, err := f.load()
	if err != nil {
		return Record{}, false
	}
	r, ok := d.ByKey[string(key)]
	if !ok {
		return Record{}, false
	}
	return Record{Key: key, Payload: append([]byte(nil), r.Payload...), Done: r.Done}, true
}

// MarkDone implements Inbox.
func (f *FileInbox) MarkDone(key UpdateKey) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	d, err := f.load()
	if err != nil {
		return err
	}
	ks := string(key)
	r, ok := d.ByKey[ks]
	if !ok {
		return ErrNotFound
	}
	r.Done = true
	d.ByKey[ks] = r
	return f.save(d)
}

// Pending implements Inbox.
func (f *FileInbox) Pending() []Record {
	f.mu.Lock()
	defer f.mu.Unlock()
	d, err := f.load()
	if err != nil {
		return nil
	}
	out := make([]Record, 0, len(d.Order))
	for _, ks := range d.Order {
		r := d.ByKey[ks]
		if !r.Done {
			out = append(out, Record{Key: UpdateKey(ks), Payload: append([]byte(nil), r.Payload...), Done: false})
		}
	}
	return out
}
