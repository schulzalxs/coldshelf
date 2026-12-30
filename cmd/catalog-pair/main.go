// Command catalog-pair builds an offline import from two independently
// generated and verified backup inventories. It never opens the media.
package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/CAOShurong/coldshelf/internal/catalog"
)

var digest = regexp.MustCompile("^[0-9a-f]{64}$")

type record struct {
	Path  string
	Hash  string
	Link  *string
	Size  *int64
	Mtime *int64
}

func decode(line []byte) (catalog.Entry, error) {
	var r record
	var e catalog.Entry
	if err := json.Unmarshal(line, &r); err != nil {
		return e, err
	}
	if !utf8.Valid(line) || strings.ContainsRune(r.Path, utf8.RuneError) || r.Path == "" || r.Path == "." || r.Path == ".." || strings.HasPrefix(r.Path, "../") || strings.ContainsAny(r.Path, "\\\x00") || path.IsAbs(r.Path) || path.Clean(r.Path) != r.Path || r.Size == nil || *r.Size < 0 || r.Mtime == nil {
		return e, errors.New("invalid path, size or timestamp")
	}
	e = catalog.Entry{Path: r.Path, ParentPath: path.Dir(r.Path), Name: path.Base(r.Path), ModifiedAt: time.Unix(0, *r.Mtime), Size: *r.Size}
	if e.ParentPath == "." {
		e.ParentPath = ""
	}
	e.Hidden = strings.HasPrefix(e.Name, ".")
	switch {
	case r.Link != nil && r.Hash == "" && e.Size == 0:
		e.Kind = "symlink"
	case r.Link == nil && r.Hash == "" && e.Size == 0:
		e.Kind = "directory"
	case r.Link == nil && digest.MatchString(r.Hash):
		e.Hash = "sha256:" + r.Hash
		e.Kind = "file"
		e.Extension = strings.ToLower(strings.TrimPrefix(path.Ext(e.Name), "."))
	default:
		return e, errors.New("invalid digest or file kind")
	}
	return e, nil
}

func add(ctx context.Context, c *catalog.Catalog, d catalog.NewDrive, filename, expected string) error {
	f, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer f.Close()
	drive, err := c.CreateDrive(ctx, d)
	if err != nil {
		return err
	}
	w, err := c.StartSnapshot(ctx, drive.ID, drive.SourcePath, "full")
	if err != nil {
		return err
	}
	defer w.Fail(errors.New("incomplete manifest"))
	h := sha256.New()
	scan := bufio.NewScanner(io.TeeReader(f, h))
	scan.Buffer(make([]byte, 65536), 1<<20)
	files := 0
	for i := 1; scan.Scan(); i++ {
		e, err := decode(scan.Bytes())
		if err != nil {
			return fmt.Errorf("line %d: %w", i, err)
		}
		if e.Kind == "file" {
			files++
		}
		if err = w.Add(e); err != nil {
			return err
		}
	}
	if err = scan.Err(); err != nil {
		return err
	}
	if files == 0 || fmt.Sprintf("%x", h.Sum(nil)) != expected {
		return errors.New("empty or mismatched inventory")
	}
	_, err = w.Complete()
	return err
}

func build(output, source, backup, expected string, a, b catalog.NewDrive) error {
	if !digest.MatchString(expected) {
		return errors.New("supply a verified SHA-256 manifest digest")
	}
	x, err := os.Stat(source)
	if err != nil {
		return err
	}
	y, err := os.Stat(backup)
	if err != nil {
		return err
	}
	if !x.Mode().IsRegular() || !y.Mode().IsRegular() || os.SameFile(x, y) {
		return errors.New("two separate inventory files required")
	}
	dir, err := os.MkdirTemp(filepath.Dir(output), ".pair-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	tmp := filepath.Join(dir, "pair.db")
	c, err := catalog.Open(tmp)
	if err != nil {
		return err
	}
	ctx := context.Background()
	err = add(ctx, c, a, source, expected)
	if err == nil {
		err = add(ctx, c, b, backup, expected)
	}
	closeErr := c.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if _, err = os.Lstat(tmp + "-wal"); !os.IsNotExist(err) {
		return errors.New("catalog journal still present")
	}
	if err = os.Chmod(tmp, 0600); err != nil {
		return err
	}
	return os.Link(tmp, output)
}

func main() {
	out := flag.String("output", "", "new, private SQLite file")
	source := flag.String("source", "", "source inventory JSONL")
	backup := flag.String("backup", "", "read-back inventory JSONL")
	expected := flag.String("digest", "", "verified inventory SHA-256")
	serial := flag.String("serial", "", "backup device serial")
	uuid := flag.String("uuid", "", "backup filesystem UUID")
	var a, b catalog.NewDrive
	flag.StringVar(&a.Name, "source-name", "", "catalog name for the source")
	flag.StringVar(&b.Name, "backup-name", "", "catalog name for the backup")
	flag.StringVar(&a.SourcePath, "source-root", "", "source path at copy time")
	flag.StringVar(&b.SourcePath, "backup-root", "", "destination path at read-back")
	flag.StringVar(&a.Notes, "note", "", "source snapshot and exclusions")
	flag.Parse()
	if *out == "" || a.Name == "" || b.Name == "" || a.SourcePath == "" || b.SourcePath == "" {
		flag.Usage()
		os.Exit(2)
	}
	a.Tags = []string{"copy-source"}
	b.Notes = a.Notes
	b.Tags = []string{"verified-backup"}
	if *serial != "" {
		b.Tags = append(b.Tags, "serial:"+*serial)
	}
	if *uuid != "" {
		b.Fingerprint = "volume:" + strings.ToLower(*uuid)
	}
	if err := build(*out, *source, *backup, *expected, a, b); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
