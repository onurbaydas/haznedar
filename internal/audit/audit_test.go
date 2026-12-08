package audit

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestLogRotateAndCSV(t *testing.T) {
	l := New(filepath.Join(t.TempDir(), "audit.log"))
	l.max = 200
	for i := 0; i < 10; i++ {
		if err := l.Add(Entry{User: "alice", Action: "PUT /api/v1/shares", Status: 202, Detail: `a,"b"`}); err != nil {
			t.Fatal(err)
		}
	}
	es := l.Entries()
	if len(es) == 0 || len(es) > 10 {
		t.Fatalf("entries: %d", len(es))
	}
	var b bytes.Buffer
	if err := CSV(&b, es[:1]); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), `"a,""b"""`) || !strings.HasPrefix(b.String(), "time,user,") {
		t.Fatalf("csv: %s", b.String())
	}
}
