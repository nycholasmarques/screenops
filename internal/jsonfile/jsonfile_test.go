package jsonfile

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type doc struct {
	B string            `json:"b"`
	A int               `json:"a"`
	M map[string]string `json:"m,omitempty"`
}

func TestWriteKeepsBackupAndIsDeterministic(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "x.json")
	if err := Write(p, doc{B: "one", A: 1, M: map[string]string{"z": "1", "a": "<2>"}}); err != nil {
		t.Fatal(err)
	}
	first, _ := os.ReadFile(p)
	want := "{\n  \"b\": \"one\",\n  \"a\": 1,\n  \"m\": {\n    \"a\": \"<2>\",\n    \"z\": \"1\"\n  }\n}\n"
	if string(first) != want {
		t.Fatalf("output:\n%s\nwant:\n%s", first, want)
	}
	if _, err := os.Stat(p + ".bak"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("no .bak expected for a new file")
	}

	if err := Write(p, doc{B: "two", A: 2}); err != nil {
		t.Fatal(err)
	}
	bak, _ := os.ReadFile(p + ".bak")
	if string(bak) != want {
		t.Fatal(".bak must hold the previous version")
	}
	var got doc
	if err := Read(p, &got); err != nil || got.B != "two" {
		t.Fatalf("read back: %+v %v", got, err)
	}
	// Writing identical content must not replace the backup with it.
	if err := Write(p, doc{B: "two", A: 2}); err != nil {
		t.Fatal(err)
	}
	if bak2, _ := os.ReadFile(p + ".bak"); string(bak2) != want {
		t.Fatal("an unchanged write must keep the older .bak")
	}
	entries, _ := os.ReadDir(filepath.Dir(p))
	if len(entries) != 2 {
		t.Fatalf("temp files left behind: %v", entries)
	}
}

func TestReadErrors(t *testing.T) {
	dir := t.TempDir()
	var d doc
	if err := Read(filepath.Join(dir, "missing.json"), &d); !errors.Is(err, ErrNotExist) {
		t.Fatalf("want ErrNotExist, got %v", err)
	}
	bad := filepath.Join(dir, "bad.json")
	os.WriteFile(bad, []byte("{"), 0o600)
	if err := Read(bad, &d); err == nil {
		t.Fatal("corrupt JSON must fail")
	}
	unknown := filepath.Join(dir, "u.json")
	os.WriteFile(unknown, []byte(`{"b":"x","future":true}`), 0o600)
	if err := Read(unknown, &d); err != nil || d.B != "x" {
		t.Fatalf("unknown fields must be ignored: %v", err)
	}
}

func TestReadFileLimit(t *testing.T) {
	dir := t.TempDir()
	big := filepath.Join(dir, "big.json")
	f, err := os.Create(big)
	if err != nil {
		t.Fatal(err)
	}
	// A sparse file just over the limit: nothing is written but its size.
	if err := f.Truncate(MaxSize + 1); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if _, err := ReadFile(big); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("want ErrTooLarge, got %v", err)
	}
	var v doc
	if err := Read(big, &v); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("Read: want ErrTooLarge, got %v", err)
	}
	ok := filepath.Join(dir, "ok.json")
	if err := os.WriteFile(ok, []byte(`{"b":"x","a":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Read(ok, &v); err != nil || v.A != 1 {
		t.Fatalf("small file: %+v %v", v, err)
	}
}
