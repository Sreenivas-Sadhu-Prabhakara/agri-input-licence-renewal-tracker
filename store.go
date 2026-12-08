package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/sreenivas-sadhu-prabhakara/agri-input-licence-renewal-tracker/internal/licence"
)

// Store keeps the register in memory and on disk in one plain JSON file, and
// the scanned documents in a folder beside it named after the file
// (dealer-data.json keeps its scans in dealer-data-docs/). Back up both by
// copying them. Every write goes to a temporary file in the same directory
// and is renamed into place, so a crash leaves the previous good copy intact.
type Store struct {
	mu       sync.RWMutex
	path     string
	docs     string
	register *licence.Register
}

// OpenStore loads the data file, or starts an empty register if there is none.
// Nothing is created on disk until something is saved.
func OpenStore(path string) (*Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("data file %s: %w", path, err)
	}
	s := &Store{
		path:     absolute,
		docs:     strings.TrimSuffix(absolute, filepath.Ext(absolute)) + "-docs",
		register: licence.New(),
	}
	raw, err := os.ReadFile(absolute)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && len(raw) == 0) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the data file %s: %w", absolute, err)
	}
	loaded := &licence.Register{}
	if err := json.Unmarshal(raw, loaded); err != nil {
		return nil, fmt.Errorf("the data file %s is not valid JSON: %w", absolute, err)
	}
	loaded.Normalise()
	s.register = loaded
	return s, nil
}

func (s *Store) Path() string    { return s.path }
func (s *Store) DocsDir() string { return s.docs }

// Read runs fn under a read lock. fn must not keep or change the register.
func (s *Store) Read(fn func(r *licence.Register)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.register)
}

// Write runs fn on a copy of the register and, if fn succeeds and the copy is
// saved, makes the copy current. A failed edit or a failed save leaves both
// memory and disk as they were.
func (s *Store) Write(fn func(r *licence.Register) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	work, err := clone(s.register)
	if err != nil {
		return err
	}
	if err := fn(work); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(work, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode the register: %w", err)
	}
	if err := writeAtomic(s.path, append(raw, '\n')); err != nil {
		return err
	}
	s.register = work
	return nil
}

func clone(r *licence.Register) (*licence.Register, error) {
	raw, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	out := &licence.Register{}
	if err := json.Unmarshal(raw, out); err != nil {
		return nil, err
	}
	return out, nil
}

// docName is the only shape of file name the store ever creates or opens, so
// a stored name can never point outside the docs folder.
var docName = regexp.MustCompile(`^[0-9a-f]{32}\.(pdf|jpg|png|webp)$`)

// SaveDoc writes a scan into the docs folder under a fresh random name.
func (s *Store) SaveDoc(raw []byte, ext string) (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	name := hex.EncodeToString(b) + "." + ext
	if !docName.MatchString(name) {
		return "", fmt.Errorf("cannot store a .%s file", ext)
	}
	if err := writeAtomic(filepath.Join(s.docs, name), raw); err != nil {
		return "", err
	}
	return name, nil
}

// OpenDoc opens a stored scan by its stored name.
func (s *Store) OpenDoc(name string) (io.ReadCloser, error) {
	if !docName.MatchString(name) {
		return nil, fmt.Errorf("%q is not a stored document", name)
	}
	return os.Open(filepath.Join(s.docs, name))
}

// DeleteDoc removes a stored scan. A file that is already gone is not an error.
func (s *Store) DeleteDoc(name string) error {
	if !docName.MatchString(name) {
		return fmt.Errorf("%q is not a stored document", name)
	}
	err := os.Remove(filepath.Join(s.docs, name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// writeAtomic writes owner-only: a temporary file beside the target, flushed,
// then renamed over it.
func writeAtomic(path string, raw []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("could not create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("could not write beside %s: %w", path, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // harmless once renamed
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("could not set permissions on %s: %w", tmpName, err)
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("could not write %s: %w", tmpName, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("could not flush %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("could not close %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("could not replace %s: %w", path, err)
	}
	return nil
}
