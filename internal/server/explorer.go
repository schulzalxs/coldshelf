package server

import (
	"errors"
	"net/http"
	"strconv"
)

func (s *Server) folders(w http.ResponseWriter, r *http.Request) {
	d, err := s.catalog.GetDrive(r.Context(), r.PathValue("id"))
	if err != nil || d.LatestSnapshotID == nil {
		writeError(w, 404, errors.New("snapshot not found"))
		return
	}
	v, err := s.catalog.Folders(r.Context(), *d.LatestSnapshotID)
	respond(w, v, err)
}
func (s *Server) copies(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if hash := q.Get("hash"); hash != "" {
		size, err := strconv.ParseInt(q.Get("size"), 10, 64)
		if err != nil {
			writeError(w, 400, err)
			return
		}
		v, err := s.catalog.Occurrences(r.Context(), hash, size, queryInt(r, "offset", 0))
		respond(w, v, err)
		return
	}
	v, err := s.catalog.CopyGroups(r.Context(), q.Get("scope"), q.Get("drive"), queryInt(r, "offset", 0))
	respond(w, v, err)
}
func (s *Server) compare(w http.ResponseWriter, r *http.Request) {
	select {
	case s.comparing <- struct{}{}:
		defer func() { <-s.comparing }()
	case <-r.Context().Done():
		return
	}
	q := r.URL.Query()
	v, err := s.catalog.Compare(r.Context(), q.Get("left"), q.Get("right"), q.Get("from"), q.Get("to"), q.Get("focus"), q.Get("filter"), queryInt(r, "offset", 0))
	respond(w, v, err)
}
