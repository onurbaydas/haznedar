package store

import (
	"os"
	"path/filepath"
	"testing"
)

type thing struct {
	ID string `json:"id"`
	N  int    `json:"n"`
}

func (t thing) Key() string { return t.ID }

func TestCollRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	c := C[thing](s, "things")
	c.Put(thing{"b", 2})
	c.Put(thing{"a", 1})
	s2, _ := Open(dir)
	got := C[thing](s2, "things").List()
	if len(got) != 2 || got[0].ID != "a" || got[1].N != 2 {
		t.Fatalf("%+v", got)
	}
	C[thing](s2, "things").Delete("a")
	if _, ok := C[thing](s2, "things").Get("a"); ok {
		t.Fatal("not deleted")
	}
}

func TestDamagedStateIsKept(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "state.json"), []byte("{"), 0o600)
	if _, err := Open(dir); err == nil {
		t.Fatal("accepted damaged state")
	}
}
