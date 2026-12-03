package importer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"kiettran.site/portfolio/internal/content"
	"kiettran.site/portfolio/internal/database"
)

func phase9Studio(t *testing.T, config Config) (*http.ServeMux, *content.Store) {
	t.Helper()
	config.PrivateDir = t.TempDir()
	ctx := context.Background()
	db, err := database.Open(ctx, filepath.Join(config.PrivateDir, "imports.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	store := &content.Store{DB: db}
	mux := http.NewServeMux()
	if err := Register(mux, store, func(w http.ResponseWriter, _ *http.Request, status int, _ string, body template.HTML) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}, func(*http.Request) string { return "fixture" }, config); err != nil {
		t.Fatal(err)
	}
	return mux, store
}

func TestReviewBudgetBoundsCombinedSnapshots(t *testing.T) {
	_, store := phase9Studio(t, Config{})
	ctx := context.Background()
	tx, err := store.DB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	now := time.Now().Unix()
	job, err := tx.ExecContext(ctx, "INSERT INTO import_jobs(mode,status,created,updated) VALUES('manual','review',?,?)", now, now)
	if err != nil {
		t.Fatal(err)
	}
	jobID, err := job.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	source, err := tx.ExecContext(ctx, "INSERT INTO import_sources(job_id,name,created) VALUES(?,?,?)", jobID, "large-portfolio.txt", now)
	if err != nil {
		t.Fatal(err)
	}
	sourceID, err := source.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	body := strings.Repeat("Synthetic operations evidence. ", 3000)
	for i := 0; i < maxJobChanges; i++ {
		title := fmt.Sprintf("Synthetic project %d", i)
		previous := content.Record{Kind: "projects", Title: title, Slug: content.Slug(title), Body: body}
		updated := previous
		updated.Summary = "Updated practice evidence"
		proposal := change{State: "update", Candidate: Candidate{Kind: "projects", Title: title, Body: body}, Before: previous, After: updated}
		err := writeChange(ctx, tx, jobID, sourceID, proposal)
		if errors.Is(err, errReviewBudget) && i > 1 {
			return
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Fatal("job accepted review content beyond its byte limit")
}

func TestDraftOnlyApplyRollsBackOnConflict(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := database.Open(ctx, filepath.Join(dir, "imports.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	store := &content.Store{DB: db}
	docker, err := store.Save(ctx, content.Record{Kind: "skills", Title: "Docker", Enabled: true, Summary: "Published detail"})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetPublication(ctx, docker.ID, docker.Version, true); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	if err := Register(mux, store, func(w http.ResponseWriter, _ *http.Request, status int, _ string, body template.HTML) {
		w.WriteHeader(status)
		w.Write([]byte(body))
	}, func(*http.Request) string { return "fixture" }, Config{PrivateDir: dir}); err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	upload := multipart.NewWriter(&body)
	if err := upload.WriteField("mode", "structured"); err != nil {
		t.Fatal(err)
	}
	if err := upload.WriteField("retain", "yes"); err != nil {
		t.Fatal(err)
	}
	file, err := upload.CreateFormFile("sources", "review.json")
	if err != nil {
		t.Fatal(err)
	}
	payload := `{"version":1,"records":[
		{"kind":"projects","title":"Registry fixture"},
		{"kind":"skills","title":"docker engine","summary":"Proposed detail"},
		{"kind":"skills","title":"DOCKER","summary":"Proposed detail"}
	]}`
	if _, err := file.Write([]byte(payload)); err != nil {
		t.Fatal(err)
	}
	if err := upload.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/admin/imports", &body)
	req.Header.Set("Content-Type", upload.FormDataContentType())
	if err := req.ParseMultipartForm(1 << 20); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { req.MultipartForm.RemoveAll() })
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, req)
	if response.Code != 303 {
		t.Fatalf("upload: %d %s", response.Code, response.Body.String())
	}
	location := response.Header().Get("Location")
	id := idValue(strings.TrimPrefix(location, "/admin/imports/"))
	changes, err := readChanges(ctx, db, id)
	if err != nil || len(changes) != 3 || changes[0].State != "new" || changes[1].State != "update" || changes[2].State != "duplicate" {
		t.Fatalf("proposals: %#v %v", changes, err)
	}
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w
	}
	post := func(path string, values url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(values.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	review := get(location)
	if review.Code != 200 || !strings.Contains(review.Body.String(), "Proposed detail") || !strings.Contains(review.Body.String(), "Published detail") {
		t.Fatalf("review did not show both sides: %d", review.Code)
	}
	if _, err := store.PublicOne(ctx, "projects", "registry-fixture"); !errors.Is(err, content.ErrMissing) {
		t.Fatalf("import leaked publicly: %v", err)
	}
	sourceURL := location + "/source/" + strconv.FormatInt(changes[0].SourceID, 10)
	if original := get(sourceURL); original.Code != 200 || original.Body.String() != payload || !strings.HasPrefix(original.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("private attachment: %d", original.Code)
	}
	docker.Summary = "Concurrent edit"
	if _, err := store.Save(ctx, docker); err != nil {
		t.Fatal(err)
	}
	if failed := post(location+"/apply", url.Values{"batch": {"all"}}); failed.Code != 409 {
		t.Fatalf("concurrent apply: %d %s", failed.Code, failed.Body.String())
	}
	if drafts, err := store.Drafts(ctx, "projects"); err != nil || len(drafts) != 0 {
		t.Fatalf("transaction wrote partial drafts: %v %v", drafts, err)
	}
	selected := strconv.FormatInt(changes[0].ID, 10)
	if success := post(location+"/apply", url.Values{"changes": {selected}}); success.Code != 303 {
		t.Fatalf("selected apply: %d %s", success.Code, success.Body.String())
	}
	if drafts, err := store.Drafts(ctx, "projects"); err != nil || len(drafts) != 1 || drafts[0].Slug != "registry-fixture" {
		t.Fatalf("applied draft missing: %v %v", drafts, err)
	}
	if _, err := store.PublicOne(ctx, "projects", "registry-fixture"); !errors.Is(err, content.ErrMissing) {
		t.Fatalf("draft leaked after apply: %v", err)
	}
	if old, err := store.PublicOne(ctx, "skills", "docker"); err != nil || old.Summary != "Published detail" {
		t.Fatalf("published snapshot changed: %v %v", old, err)
	}
	if replay := post(location+"/apply", url.Values{"changes": {selected}}); replay.Code != 409 {
		t.Fatalf("replay accepted: %d", replay.Code)
	}
	if removed := post(sourceURL+"/delete", url.Values{"confirm": {"yes"}}); removed.Code != 303 {
		t.Fatalf("source removal: %d %s", removed.Code, removed.Body.String())
	}
	if removed := get(sourceURL); removed.Code != 404 {
		t.Fatalf("source still downloadable: %d", removed.Code)
	}
}
