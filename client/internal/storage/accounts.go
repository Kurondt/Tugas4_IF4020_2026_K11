// Package storage manages the client's local CKKS keys and account backups.
package storage

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

func (a *Account) MarkActivated() {
	a.PendingActivation = false
	a.ActivationRejected = false
	a.InitialBalance = ""
}

// Open creates the account directory if needed.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return &Store{dir: dir}, nil
}

// Lock serializes updates for one account and returns its unlock function.
func (s *Store) Lock(id string) func() {
	s.mu.Lock()
	if s.locks == nil {
		s.locks = make(map[string]*accountLock)
	}
	lock := s.locks[id]
	if lock == nil {
		lock = &accountLock{}
		s.locks[id] = lock
	}
	lock.users++
	s.mu.Unlock()

	lock.mu.Lock()
	return func() {
		lock.mu.Unlock()
		s.mu.Lock()
		lock.users--
		if lock.users == 0 {
			delete(s.locks, id)
		}
		s.mu.Unlock()
	}
}

func ValidUserID(id string) bool {
	return len(id) > 0 && len(id) <= 128 && id != "." && id != ".." &&
		strings.TrimSpace(id) == id && !strings.ContainsAny(id, "/\\") &&
		strings.IndexFunc(id, unicode.IsControl) == -1
}

func (s *Store) path(id string) string {
	return filepath.Join(s.dir, fmt.Sprintf("%x.json", sha256.Sum256([]byte(id))))
}

func readAccount(path string) (Account, error) {
	var saved Account
	data, err := os.ReadFile(path)
	if err != nil {
		return saved, err
	}
	err = json.Unmarshal(data, &saved)
	return saved, err
}

func (s *Store) Get(id string) (Account, error) {
	return readAccount(s.path(id))
}

func (s *Store) List() ([]AccountInfo, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, err
	}
	list := make([]AccountInfo, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		saved, err := readAccount(filepath.Join(s.dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		list = append(list, saved.AccountInfo)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].UserID < list[j].UserID })
	return list, nil
}

func (s *Store) Save(saved Account) error {
	file, err := os.CreateTemp(s.dir, ".account-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if err := json.NewEncoder(file).Encode(saved); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), s.path(saved.UserID))
}
