package catalog

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"testing"
)

func TestExploreSnapshots(t *testing.T) {
	c, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ctx := context.Background()
	seq := 0
	add := func(serial string) Drive {
		seq++
		d, err := c.CreateDrive(ctx, NewDrive{Name: fmt.Sprint("Disk ", seq), SourcePath: "/test", Tags: []string{"serial:" + serial}})
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	sha := "sha256:" + strings.Repeat("1", 64)
	makeSnap := func(d Drive, prefix string, files map[string]string, bad bool) Snapshot {
		w, err := c.StartSnapshot(ctx, d.ID, d.SourcePath, "full")
		if err != nil {
			t.Fatal(err)
		}
		files[prefix] = "directory"
		for p, h := range files {
			e := Entry{Path: p, ParentPath: path.Dir(p), Name: path.Base(p), Kind: "file", Size: 12, Hash: h}
			if h == "directory" {
				e.Kind = h
				e.Size = 0
				e.Hash = ""
			}
			if e.ParentPath == "." {
				e.ParentPath = ""
			}
			if err := w.Add(e); err != nil {
				t.Fatal(err)
			}
		}
		if bad {
			w.AddError()
		}
		snap, err := w.Complete()
		if err != nil {
			t.Fatal(err)
		}
		return snap
	}
	a, b, d := add("AAA"), add("BBB"), add("aaa")
	makeSnap(a, "old", map[string]string{"old/photo": sha}, false)
	s := makeSnap(a, "photos", map[string]string{"photos/f": "directory", "photos/f/a": sha, "photos/quick": "quick:test", "photos/new": sha, "photos2": "directory", "photos2/not-in-root": sha}, false)
	makeSnap(b, "copy", map[string]string{"copy/f": "directory", "copy/f/a": sha, "copy/quick": "quick:test", "copy/extra": sha}, true)
	makeSnap(d, "root", map[string]string{"root/item": sha}, false)
	folders, err := c.Folders(ctx, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	totals := map[string]int64{}
	for _, f := range folders {
		totals[f.Path] = f.Bytes
	}
	if totals[""] != 48 || totals["photos"] != 36 || totals["photos/f"] != 12 {
		t.Fatal(totals)
	}
	diff, err := c.Compare(ctx, a.ID, b.ID, "photos", "copy", "", "", 0)
	if err != nil || diff.Counts["equal"] != 1 || diff.Counts["unknown"] != 1 || diff.Counts["missing"] != 1 || diff.Counts["extra"] != 1 || diff.Total != 3 || diff.Errors != 1 {
		t.Fatalf("%+v %v", diff, err)
	}
	if diff.Differences[0].Status != "extra" || diff.Differences[0].Elsewhere == "" {
		t.Fatal("missing alternate location")
	}
	sub, err := c.Compare(ctx, a.ID, b.ID, "photos", "copy", "f", "", 0)
	if err != nil || sub.Total != 0 || sub.Counts["equal"] != 1 {
		t.Fatal(sub, err)
	}
	if _, err := c.Compare(ctx, a.ID, b.ID, "typo", "copy", "", "", 0); err == nil {
		t.Fatal("unknown root")
	}
	for _, scope := range []string{"across", "within", "all"} {
		groups, err := c.CopyGroups(ctx, scope, "", 0)
		if err != nil || len(groups) != 1 || groups[0].Known != 2 || groups[0].Media != 2 || groups[0].Copies != 6 {
			t.Fatal(groups, err)
		}
	}
	tags := []string{"serial:BBB", "retired"}
	if _, err := c.UpdateDrive(ctx, b.ID, DrivePatch{Tags: &tags}); err != nil {
		t.Fatal(err)
	}
	result, err := c.Occurrences(ctx, sha, 12, 0)
	if err != nil || len(result) != 4 {
		t.Fatal(result, err)
	}
	if groups, err := c.CopyGroups(ctx, "across", "", 0); err != nil || len(groups) != 0 {
		t.Fatal(groups, err)
	}
	files := map[string]string{}
	for i := range 100 {
		hash := fmt.Sprintf("sha256:%064x", i)
		files[fmt.Sprintf("data/a%d", i)] = hash
		files[fmt.Sprintf("data/b%d", i)] = hash
	}
	makeSnap(d, "data", files, false)
	groups, err := c.CopyGroups(ctx, "within", d.ID, 80)
	if err != nil || len(groups) != 20 || groups[0].Total != 100 {
		t.Fatal(len(groups), err)
	}
}
