// Package runs stores test cases and an append-only JSONL log of results.
package runs

import (
	"bufio"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	maxLog   = 10 << 20 // rotate at 10 MiB, keeping one old file
	maxCases = 50
)

type Case struct {
	ID     string   `json:"id"`
	Line   string   `json:"line"`
	Type   string   `json:"type"`
	Expect []string `json:"expect"` // parser or scenario names that must match
}

type Result struct {
	ID      string    `json:"id"`
	Time    time.Time `json:"time"`
	CaseID  string    `json:"case_id,omitempty"`
	Line    string    `json:"line"`
	Type    string    `json:"type"`
	Output  string    `json:"output"`
	Error   string    `json:"error,omitempty"`
	Missing []string  `json:"missing,omitempty"`
	Pass    *bool     `json:"pass,omitempty"`
	Rev     string    `json:"rev"` // hash of your YAML files at test time
}

// Store is not safe for concurrent use; the caller holds a lock.
type Store struct{ Dir string }

func NewID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Missing returns expected names that have no green line in explain output.
func Missing(output string, expect []string) []string {
	var missing []string
	for _, name := range expect {
		found := false
		for _, l := range strings.Split(output, "\n") {
			if strings.Contains(l, "🟢") && slices.Contains(strings.Fields(l), name) {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, name)
		}
	}
	return missing
}

// Rev hashes the given file contents.
func Rev(parts []string) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:8]
}

func (s Store) LogPath() string   { return filepath.Join(s.Dir, "results.jsonl") }
func (s Store) casesPath() string { return filepath.Join(s.Dir, "cases.json") }

func (s Store) Cases() ([]Case, error) {
	b, err := os.ReadFile(s.casesPath())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var c []Case
	return c, json.Unmarshal(b, &c)
}

func (s Store) saveCases(c []Case) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.casesPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.casesPath())
}

func (s Store) AddCase(c Case) error {
	all, err := s.Cases()
	if err != nil {
		return err
	}
	if len(all) >= maxCases {
		return errors.New("case limit reached")
	}
	c.ID = NewID()
	return s.saveCases(append(all, c))
}

func (s Store) DeleteCase(id string) error {
	all, err := s.Cases()
	if err != nil {
		return err
	}
	return s.saveCases(slices.DeleteFunc(all, func(c Case) bool { return c.ID == id }))
}

func (s Store) Append(r Result) error {
	if fi, err := os.Stat(s.LogPath()); err == nil && fi.Size() > maxLog {
		if err := os.Rename(s.LogPath(), s.LogPath()+".1"); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(s.LogPath(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	return errors.Join(json.NewEncoder(f).Encode(r), f.Close())
}

// Recent returns up to n results, newest first.
func (s Store) Recent(n int) ([]Result, error) {
	f, err := os.Open(s.LogPath())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []Result
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 4<<20)
	for sc.Scan() {
		var r Result
		if json.Unmarshal(sc.Bytes(), &r) == nil {
			out = append(out, r)
			if len(out) > n {
				out = out[1:]
			}
		}
	}
	slices.Reverse(out)
	return out, sc.Err()
}

// Find looks up one result in the current log file.
func (s Store) Find(id string) (Result, error) {
	all, err := s.Recent(1 << 30)
	if err != nil {
		return Result{}, err
	}
	for _, r := range all {
		if r.ID == id {
			return r, nil
		}
	}
	return Result{}, errors.New("result not found")
}
