package main

import (
	"crypto/sha256"
	"fmt"
	"github.com/CAOShurong/coldshelf/internal/catalog"
	"os"
	"path/filepath"
	"testing"
)

func TestSeparateInventories(t *testing.T) {
	temp := t.TempDir()
	a, b, out := filepath.Join(temp, "copy"), filepath.Join(temp, "verify"), filepath.Join(temp, "output.db")
	contents := []byte(fmt.Sprintf(`{"path":"x","size":1,"mtime":10,"hash":"%x"}`, sha256.Sum256([]byte("a"))))
	for _, p := range []string{a, b} {
		if err := os.WriteFile(p, contents, 0600); err != nil {
			t.Fatal(err)
		}
	}
	sum := fmt.Sprintf("%x", sha256.Sum256(contents))
	run := func(b, sum string) error {
		return build(out, a, b, sum, catalog.NewDrive{Name: "Original", SourcePath: "/s"}, catalog.NewDrive{Name: "Copy", SourcePath: "/b"})
	}
	if run(a, sum) == nil || run(b, fmt.Sprintf("%x", sha256.Sum256(nil))) == nil {
		t.Fatal("accepted invalid inventories")
	}
	if err := run(b, sum); err != nil {
		t.Fatal(err)
	}
	if run(b, sum) == nil {
		t.Fatal("replaced existing catalog")
	}
	if _, err := decode([]byte(`{"path":"../escape","mtime":0,"size":0}`)); err == nil {
		t.Fatal("unsafe path")
	}
}
