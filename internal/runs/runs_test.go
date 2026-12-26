package runs

import "testing"

func TestMissing(t *testing.T) {
	out := "├ 🟢 me/good (+2)\n└ 🔴 me/bad\n"
	got := Missing(out, []string{"me/good", "me/bad", "me/goo"})
	if len(got) != 2 || got[0] != "me/bad" || got[1] != "me/goo" {
		t.Fatal(got)
	}
}

func TestStore(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	for _, id := range []string{"a", "b", "c"} {
		if err := s.Append(Result{ID: id}); err != nil {
			t.Fatal(err)
		}
	}
	r, err := s.Recent(2)
	if err != nil || len(r) != 2 || r[0].ID != "c" {
		t.Fatal(r, err)
	}
	if err := s.AddCase(Case{Line: "x"}); err != nil {
		t.Fatal(err)
	}
	c, _ := s.Cases()
	if err := s.DeleteCase(c[0].ID); err != nil {
		t.Fatal(err)
	}
	if c, _ = s.Cases(); len(c) != 0 {
		t.Fatal(c)
	}
}
