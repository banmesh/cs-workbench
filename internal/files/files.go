// Package files gives access to parser and scenario YAML files only.
package files

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
)

var nameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}\.yaml$`)

var dirs = map[string]string{
	"parser":   "parsers/s01-parse",
	"scenario": "scenarios",
}

type Store struct{ Root string }

func (s Store) path(kind, name string) (string, error) {
	dir, ok := dirs[kind]
	if !ok || !nameRe.MatchString(name) {
		return "", errors.New("invalid kind or file name (use lowercase, digits, - or _, ending in .yaml)")
	}
	p := filepath.Join(s.Root, dir, name)
	// Hub items are symlinks. They are read-only here.
	fi, err := os.Lstat(p)
	if err == nil && !fi.Mode().IsRegular() {
		return "", errors.New("that name belongs to a hub item; choose another one")
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	return p, nil
}

// List returns your own files (not hub symlinks).
func (s Store) List(kind string) []string {
	entries, err := os.ReadDir(filepath.Join(s.Root, dirs[kind]))
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.Type().IsRegular() && nameRe.MatchString(e.Name()) {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

func (s Store) Read(kind, name string) (string, error) {
	p, err := s.path(kind, name)
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(p)
	return string(b), err
}

// Save writes the file, runs check, and restores the old state if check fails.
func (s Store) Save(kind, name, content string, check func() (string, error)) (string, error) {
	p, err := s.path(kind, name)
	if err != nil {
		return "", err
	}
	old, readErr := os.ReadFile(p)
	if readErr != nil && !errors.Is(readErr, fs.ErrNotExist) {
		return "", readErr
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		return "", err
	}
	out, err := check()
	if err == nil {
		return out, nil
	}
	var restoreErr error
	if readErr == nil {
		restoreErr = os.WriteFile(p, old, 0o644)
	} else {
		restoreErr = os.Remove(p)
	}
	return out, errors.Join(err, restoreErr)
}
