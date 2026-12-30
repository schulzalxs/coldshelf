package server_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CAOShurong/coldshelf/internal/catalog"
	"github.com/CAOShurong/coldshelf/internal/server"
)

func TestAPIAndSecurityBoundary(t *testing.T) {
	t.Parallel()
	db, err := catalog.Open(filepath.Join(t.TempDir(), "catalog.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	srv, err := server.New(db, "test")
	if err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodGet, "http://localhost/api/health", nil)
	response := httptest.NewRecorder()
	srv.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Header().Get("Content-Security-Policy") == "" {
		t.Fatalf("health response: %d %#v", response.Code, response.Header())
	}
	request = httptest.NewRequest(http.MethodGet, "http://localhost/", nil)
	response = httptest.NewRecorder()
	srv.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Header().Get("Location") != "" || !bytes.Contains(response.Body.Bytes(), []byte("Know what’s on the shelf")) {
		t.Fatalf("embedded UI response: %d location=%q", response.Code, response.Header().Get("Location"))
	}

	request = httptest.NewRequest(http.MethodGet, "http://attacker.test/api/health", nil)
	response = httptest.NewRecorder()
	srv.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("expected hostile Host rejection, got %d", response.Code)
	}

	payload, _ := json.Marshal(server.ScanRequest{Name: "Ambiguous Drive", Path: filepath.Join("relative", "path")})
	request = httptest.NewRequest(http.MethodPost, "http://localhost/api/scans", bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	response = httptest.NewRecorder()
	srv.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "must be absolute") {
		t.Fatalf("expected relative scan path rejection, got %d %s", response.Code, response.Body.String())
	}

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "needle.txt"), []byte("found"), 0o644); err != nil {
		t.Fatal(err)
	}
	payload, _ = json.Marshal(server.ScanRequest{Name: "Test Drive", Path: root, HashMode: "full"})
	request = httptest.NewRequest(http.MethodPost, "http://localhost/api/scans", bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	response = httptest.NewRecorder()
	srv.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusAccepted {
		t.Fatalf("start scan: %d %s", response.Code, response.Body.String())
	}
	var job struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &job); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		request = httptest.NewRequest(http.MethodGet, "http://localhost/api/jobs/"+job.ID, nil)
		response = httptest.NewRecorder()
		srv.Handler().ServeHTTP(response, request)
		var status struct{ Status, Error string }
		if err := json.Unmarshal(response.Body.Bytes(), &status); err != nil {
			t.Fatal(err)
		}
		if status.Status == "complete" {
			break
		}
		if status.Status == "failed" {
			t.Fatal(status.Error)
		}
		if time.Now().After(deadline) {
			t.Fatal("scan job timed out")
		}
		time.Sleep(20 * time.Millisecond)
	}
	hits, err := db.Search(context.Background(), "needle", "", 10)
	if err != nil || len(hits) != 1 {
		t.Fatalf("search after API scan: %#v, %v", hits, err)
	}
}

func TestRescanRejectsWrongVolume(t *testing.T) {
	db, err := catalog.Open(filepath.Join(t.TempDir(), "catalog.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	srv, err := server.New(db, "test")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	d, err := db.CreateDrive(t.Context(), catalog.NewDrive{Name: "sample", SourcePath: root, Fingerprint: "volume:11111111-2222-4444-8888-000000000001"})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(server.ScanRequest{DriveID: d.ID, Path: root})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "http://127.0.0.1:4877/api/scans", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "volume:1111") {
		t.Fatalf("expected volume mismatch, got %d %s", w.Code, w.Body.String())
	}
}

func TestEmbeddedUIAssetVersions(t *testing.T) {
	db, err := catalog.Open(filepath.Join(t.TempDir(), "ui.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	srv, err := server.New(db, "dev")
	if err != nil {
		t.Fatal(err)
	}
	get := func(path string) *httptest.ResponseRecorder {
		res := httptest.NewRecorder()
		srv.Handler().ServeHTTP(res, httptest.NewRequest("GET", "http://localhost/"+path, nil))
		return res
	}
	home := get("")
	if home.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("stale HTML could reference an older bundle")
	}
	for _, name := range []string{"app.js", "styles.css", "explorer.js", "explorer.css"} {
		asset := get(name)
		hash := sha256.Sum256(asset.Body.Bytes())
		link := fmt.Sprintf("%s?v=%x", name, hash[:8])
		if !strings.Contains(home.Body.String(), `"/`+link+`"`) {
			t.Errorf("missing asset link %q", link)
		}
		current := get(link)
		if current.Code != 200 || current.Header().Get("Cache-Control") != "no-cache" || !bytes.Equal(current.Body.Bytes(), asset.Body.Bytes()) {
			t.Errorf("wrong response for %s", link)
		}
	}
	if get("missing.js").Code != 404 {
		t.Fatal("missing scripts must not return HTML")
	}
}
