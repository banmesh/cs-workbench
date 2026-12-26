package files

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func ok() (string, error) { return "", nil }

func TestSave(t *testing.T) {
	s := Store{Root: t.TempDir()}
	for _, bad := range []string{"../x.yaml", "a/b.yaml", "x.yml", ".h.yaml"} {
		if _, err := s.Save("parser", bad, "a", ok); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	if _, err := s.Save("parser", "a.yaml", "good", ok); err != nil {
		t.Fatal(err)
	}
	fail := func() (string, error) { return "", errors.New("invalid") }
	if _, err := s.Save("parser", "a.yaml", "broken", fail); err == nil {
		t.Fatal("want error")
	}
	if got, _ := s.Read("parser", "a.yaml"); got != "good" {
		t.Fatalf("not restored: %q", got)
	}
	link := filepath.Join(s.Root, "parsers/s01-parse/hub.yaml")
	if err := os.Symlink("/etc/hostname", link); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Save("parser", "hub.yaml", "x", ok); err == nil {
		t.Fatal("wrote through symlink")
	}
}
