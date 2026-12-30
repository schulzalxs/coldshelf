package catalog

import (
	"context"
	"database/sql"
	"errors"
	"path"
	"strings"
)

// DiskSerial identifies the physical medium. Multiple catalog roots can live
// on one medium. Tags round-trip in older v2 catalogs and offline imports.
func (d Drive) DiskSerial() string {
	for _, t := range d.Tags {
		if strings.HasPrefix(t, "serial:") {
			return strings.TrimSpace(strings.TrimPrefix(t, "serial:"))
		}
	}
	return ""
}

type Folder struct {
	Path        string `json:"path"`
	Bytes       int64  `json:"bytes"`
	Files       int64  `json:"files"`
	DirectBytes int64  `json:"direct_bytes"`
	DirectFiles int64  `json:"direct_files"`
}

// Folders reads the catalog only. Aggregate once per parent, including
// explicitly empty directories. The root has an empty relative path.
func (c *Catalog) Folders(ctx context.Context, id int64) ([]Folder, error) {
	rows, err := c.db.QueryContext(ctx, `SELECT path,0,0 FROM entries WHERE snapshot_id=? AND kind='directory'
 UNION ALL SELECT parent_path,COUNT(*),SUM(size) FROM entries WHERE snapshot_id=? AND kind='file' GROUP BY parent_path`, id, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	index := map[string]*Folder{"": {}}
	for rows.Next() {
		var p string
		var count, size int64
		if err := rows.Scan(&p, &count, &size); err != nil {
			return nil, err
		}
		for direct := true; ; direct = false {
			f := index[p]
			if f == nil {
				f = &Folder{Path: p}
				index[p] = f
			}
			f.Bytes += size
			f.Files += count
			if direct {
				f.DirectBytes += size
				f.DirectFiles += count
			}
			if p == "" {
				break
			}
			i := strings.LastIndexByte(p, '/')
			if i < 0 {
				p = ""
			} else {
				p = p[:i]
			}
		}
	}
	out := make([]Folder, 0, len(index))
	for _, v := range index {
		out = append(out, *v)
	}
	return out, rows.Err()
}

// Only complete SHA-256 fingerprints qualify. Unknown media are distinct
// catalog roots, not evidence for multiple physical disks.
const fullHash = `e.kind='file' AND e.hash<>'' AND length(e.hash)=71 AND substr(e.hash,1,7)='sha256:' AND substr(e.hash,8) NOT GLOB '*[^0-9a-f]*'`
const activeMedia = `WITH media AS (
 SELECT d.id,d.name,d.latest_snapshot_id AS sid,
 (SELECT upper(trim(substr(value,8))) FROM json_each(d.tags) WHERE substr(value,1,7)='serial:' AND length(trim(substr(value,8)))>0 LIMIT 1) AS serial,
 d.fingerprint
 FROM drives d WHERE NOT EXISTS (SELECT 1 FROM json_each(d.tags) WHERE value='retired')
 ) `

type CopyGroup struct {
	Hash    string `json:"hash"`
	Size    int64  `json:"size"`
	Example string `json:"example"`
	Copies  int    `json:"copies"`
	Media   int    `json:"media"`
	Known   int    `json:"known"`
	Total   int    `json:"total"`
}

func (c *Catalog) CopyGroups(ctx context.Context, scope, drive string, offset int) ([]CopyGroup, error) {
	rows, err := c.db.QueryContext(ctx, activeMedia+`
 , grouped AS (
 SELECT e.hash,e.size,MIN(e.name) AS example,COUNT(*) AS copies,
 COUNT(DISTINCT COALESCE('s:'||m.serial,CASE WHEN m.fingerprint LIKE 'volume:%' THEN m.fingerprint END,m.id)) AS media,
 COUNT(DISTINCT m.serial) AS known
 FROM entries e JOIN media m ON e.snapshot_id=m.sid
 WHERE `+fullHash+` AND (?='' OR m.id=?)
 GROUP BY e.hash,e.size HAVING COUNT(*)>1
 )
 SELECT *,COUNT(*) OVER() FROM grouped WHERE
 (?='all' OR (?='within' AND copies>media) OR (?='across' AND media>1))
 ORDER BY size DESC,copies DESC,hash LIMIT 40 OFFSET ?`, drive, drive, scope, scope, scope, max(0, offset))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CopyGroup{}
	for rows.Next() {
		var g CopyGroup
		if err := rows.Scan(&g.Hash, &g.Size, &g.Example, &g.Copies, &g.Media, &g.Known, &g.Total); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

type Occurrence struct {
	DuplicateFile
	Medium string `json:"medium"`
	Errors int    `json:"errors"`
	Total  int    `json:"total"`
}

func (c *Catalog) Occurrences(ctx context.Context, hash string, size int64, offset int) ([]Occurrence, error) {
	rows, err := c.db.QueryContext(ctx, activeMedia+`
 SELECT m.id,m.name,e.path,COALESCE(m.serial,''),s.error_count,COUNT(*) OVER()
 FROM entries e JOIN media m ON m.sid=e.snapshot_id JOIN snapshots s ON s.id=m.sid
 WHERE e.hash=? AND e.size=? AND `+fullHash+` ORDER BY m.serial,m.name,e.path LIMIT 80 OFFSET ?`, hash, size, max(0, offset))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Occurrence{}
	for rows.Next() {
		var f Occurrence
		if err := rows.Scan(&f.DriveID, &f.DriveName, &f.Path, &f.Medium, &f.Errors, &f.Total); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

type Comparison struct {
	Left        int64                     `json:"left"`
	Right       int64                     `json:"right"`
	Errors      int                       `json:"errors"`
	Counts      map[string]int            `json:"counts"`
	Groups      map[string]map[string]int `json:"groups"`
	Differences []Difference              `json:"differences"`
	Total       int                       `json:"total"`
}
type Difference struct {
	Elsewhere string `json:"elsewhere,omitempty"`
	LeftSize  int64  `json:"left_size"`
	RightSize int64  `json:"right_size"`
	Path      string `json:"path"`
	Status    string `json:"status"`
	Left      string `json:"left,omitempty"`
	Right     string `json:"right,omitempty"`
}
type item struct {
	name, kind, hash string
	size             int64
}
type side struct {
	id     int64
	prefix string
	rows   *sql.Rows
	item
	more bool
}

func (s *side) next() error {
	s.more = s.rows.Next()
	s.item = item{}
	if !s.more {
		return s.rows.Err()
	}
	if err := s.rows.Scan(&s.name, &s.kind, &s.size, &s.hash); err != nil {
		return err
	}
	s.name = strings.TrimPrefix(s.name, s.prefix)
	return nil
}

func (c *Catalog) openSide(ctx context.Context, drive, root string) (*side, int, error) {
	s := new(side)
	var failures int
	err := c.db.QueryRowContext(ctx, `SELECT s.id,s.error_count FROM drives d JOIN snapshots s ON s.id=d.latest_snapshot_id WHERE d.id=? AND s.status='complete'`, drive).Scan(&s.id, &failures)
	if err != nil {
		return nil, 0, err
	}
	if root != "" {
		var exists int
		if path.Clean(root) != root || strings.HasPrefix(root, "/") {
			return nil, 0, errors.New("invalid folder")
		}
		err = c.db.QueryRowContext(ctx, `SELECT 1 FROM entries WHERE snapshot_id=? AND kind='directory' AND path=?`, s.id, root).Scan(&exists)
		if err != nil {
			return nil, 0, errors.New("folder not found in current snapshot")
		}
		s.prefix = root + "/"
	}
	s.rows, err = c.db.QueryContext(ctx, `SELECT path,kind,size,CASE WHEN `+fullHash+` THEN hash ELSE '' END
 FROM entries e WHERE snapshot_id=? AND substr(path,1,length(?))=? ORDER BY path`, s.id, s.prefix, s.prefix)
	if err != nil {
		return nil, 0, err
	}
	return s, failures, nil
}

func classify(a, b item) string {
	switch {
	case a.name == "":
		return "extra"
	case b.name == "":
		return "missing"
	case a.kind != b.kind:
		return "changed"
	case a.kind == "directory":
		return "folder"
	case a.size != b.size:
		return "changed"
	case a.hash == "" || b.hash == "":
		return "unknown"
	case a.hash != b.hash:
		return "changed"
	default:
		return "equal"
	}
}

// Compare performs an ordered merge with bounded file memory. Folder counts
// describe the chosen subtree. Keep empty folders and unknown hashes visible.
func (c *Catalog) Compare(ctx context.Context, left, right, from, to, focus, filter string, offset int) (Comparison, error) {
	out := Comparison{Counts: map[string]int{}, Groups: map[string]map[string]int{}, Differences: []Difference{}}
	a, x, err := c.openSide(ctx, left, from)
	if err != nil {
		return out, err
	}
	defer a.rows.Close()
	b, y, err := c.openSide(ctx, right, to)
	if err != nil {
		return out, err
	}
	defer b.rows.Close()
	out.Left, out.Right, out.Errors = a.id, b.id, x+y
	if focus != "" {
		focus += "/"
	}
	if err := a.next(); err != nil {
		return out, err
	}
	if err := b.next(); err != nil {
		return out, err
	}
	for a.more || b.more {
		var l, r item
		takeL := !b.more || (a.more && a.name <= b.name)
		takeR := !a.more || (b.more && b.name <= a.name)
		if takeL {
			l = a.item
			if err := a.next(); err != nil {
				return out, err
			}
		}
		if takeR {
			r = b.item
			if err := b.next(); err != nil {
				return out, err
			}
		}
		p := l.name
		if p == "" {
			p = r.name
		}
		if !strings.HasPrefix(p, focus) {
			continue
		}
		rel := strings.TrimPrefix(p, focus)
		status := classify(l, r)
		out.Counts[status]++
		head, _, sub := strings.Cut(rel, "/")
		if !sub && l.kind != "directory" && r.kind != "directory" {
			head = ""
		}
		if out.Groups[head] == nil {
			out.Groups[head] = map[string]int{}
		}
		out.Groups[head][status]++
		if status == "equal" || status == "folder" || (filter != "" && filter != status) {
			continue
		}
		out.Total++
		if out.Total > max(0, offset) && len(out.Differences) < 80 {
			out.Differences = append(out.Differences, Difference{Path: p, Status: status, Left: l.hash, Right: r.hash, LeftSize: l.size, RightSize: r.size})
		}
	}
	// Resolve alternate paths for the visible page only. A second occurrence
	// does not prove a move and never cancels a missing relative path.
	for i := range out.Differences {
		d := &out.Differences[i]
		target, hash, size := b, d.Left, d.LeftSize
		if d.Status == "extra" {
			target, hash, size = a, d.Right, d.RightSize
		}
		if hash == "" || (d.Status != "extra" && d.Status != "missing") {
			continue
		}
		err := c.db.QueryRowContext(ctx, `SELECT path FROM entries
   WHERE snapshot_id=? AND kind='file' AND hash<>'' AND hash=? AND size=?
   AND substr(path,1,length(?))=? LIMIT 1`, target.id, hash, size, target.prefix, target.prefix).Scan(&d.Elsewhere)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return out, err
		}
		d.Elsewhere = strings.TrimPrefix(d.Elsewhere, target.prefix)
	}
	return out, nil
}
