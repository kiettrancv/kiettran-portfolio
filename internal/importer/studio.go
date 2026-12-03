package importer

import (
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"kiettran.site/portfolio/internal/content"
)

type Config struct {
	PrivateDir                        string
	MaxUpload                         int64
	Concurrency                       int
	SourceRetention, HistoryRetention time.Duration
	AI                                AIProvider
}

type renderer func(http.ResponseWriter, *http.Request, int, string, template.HTML)

type studio struct {
	store       *content.Store
	render      renderer
	csrf        func(*http.Request) string
	config      Config
	dir         string
	slots       chan struct{}
	maintenance sync.Mutex
	nextPrune   time.Time
}

type job struct {
	ID           int64
	Mode, Status string
	Created      time.Time
}
type source struct {
	ID                       int64
	Name, Key, Text, Problem string
}

const maxFiles = 8
const maxJobChanges = 200

//go:embed studio.html
var markup string

var studioTemplate = template.Must(template.New("import studio").Parse(markup))

func Register(mux *http.ServeMux, store *content.Store, render func(http.ResponseWriter, *http.Request, int, string, template.HTML), csrf func(*http.Request) string, config Config) error {
	if config.MaxUpload <= 0 {
		config.MaxUpload = 20 << 20
	}
	if config.Concurrency <= 0 {
		config.Concurrency = 1
	}
	if config.SourceRetention <= 0 {
		config.SourceRetention = 30 * 24 * time.Hour
	}
	if config.HistoryRetention <= 0 {
		config.HistoryRetention = 90 * 24 * time.Hour
	}
	dir := filepath.Join(config.PrivateDir, "imports")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	s := &studio{store: store, render: render, csrf: csrf, config: config, dir: dir, slots: make(chan struct{}, config.Concurrency)}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if _, err := store.DB.ExecContext(ctx, "UPDATE import_jobs SET status='failed',updated=? WHERE status='processing'", time.Now().Unix()); err != nil {
		return err
	}
	if err := s.prune(ctx); err != nil {
		return err
	}
	mux.HandleFunc("GET /admin/imports", s.index)
	mux.HandleFunc("POST /admin/imports", s.upload)
	mux.HandleFunc("GET /admin/imports/{job}", s.review)
	mux.HandleFunc("POST /admin/imports/{job}/proposal", s.saveProposal)
	mux.HandleFunc("POST /admin/imports/{job}/apply", s.apply)
	mux.HandleFunc("POST /admin/imports/{job}/reject", s.reject)
	mux.HandleFunc("POST /admin/imports/{job}/cancel", s.cancel)
	mux.HandleFunc("POST /admin/imports/{job}/retry", s.retry)
	mux.HandleFunc("POST /admin/imports/{job}/delete", s.deleteJob)
	mux.HandleFunc("GET /admin/imports/{job}/source/{source}", s.download)
	mux.HandleFunc("POST /admin/imports/{job}/source/{source}/delete", s.removeSource)
	s.registerAssist(mux)
	return nil
}

func (s *studio) page(w http.ResponseWriter, r *http.Request, status int, title, name string, data any) {
	var body bytes.Buffer
	if err := studioTemplate.ExecuteTemplate(&body, name, data); err != nil {
		http.Error(w, "Could not render Import Studio.", http.StatusInternalServerError)
		return
	}
	s.render(w, r, status, title, template.HTML(body.String()))
}

func (s *studio) notice(w http.ResponseWriter, r *http.Request, status int, message string) {
	s.page(w, r, status, "Content Import Studio", "notice", message)
}

func (s *studio) index(w http.ResponseWriter, r *http.Request) {
	if err := s.prune(r.Context()); err != nil {
		s.notice(w, r, 500, "Could not maintain import storage.")
		return
	}
	rows, err := s.store.DB.QueryContext(r.Context(), "SELECT id,mode,status,created FROM import_jobs ORDER BY id DESC LIMIT 100")
	if err != nil {
		s.notice(w, r, 500, "Could not read import history.")
		return
	}
	defer rows.Close()
	var jobs []job
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			s.notice(w, r, 500, "Could not read import history.")
			return
		}
		jobs = append(jobs, j)
	}
	if rows.Err() != nil {
		s.notice(w, r, 500, "Could not read import history.")
		return
	}
	s.page(w, r, 200, "Content Import Studio", "index", struct {
		CSRF string
		Jobs []job
		MiB  int64
		AI   bool
	}{s.csrf(r), jobs, s.config.MaxUpload >> 20, s.config.AI != nil})
}

type scanner interface{ Scan(...any) error }

func scanJob(row scanner) (job, error) {
	var j job
	var created int64
	err := row.Scan(&j.ID, &j.Mode, &j.Status, &created)
	j.Created = time.Unix(created, 0).UTC()
	return j, err
}

func (s *studio) job(ctx context.Context, id int64) (job, error) {
	return scanJob(s.store.DB.QueryRowContext(ctx, "SELECT id,mode,status,created FROM import_jobs WHERE id=?", id))
}

func (s *studio) sources(ctx context.Context, id int64) ([]source, error) {
	rows, err := s.store.DB.QueryContext(ctx, "SELECT id,name,storage_key,extracted,problem FROM import_sources WHERE job_id=? ORDER BY id", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []source
	for rows.Next() {
		var v source
		if err := rows.Scan(&v.ID, &v.Name, &v.Key, &v.Text, &v.Problem); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func idValue(raw string) int64 {
	id, _ := strconv.ParseInt(raw, 10, 64)
	if id < 0 {
		return 0
	}
	return id
}

func jobURL(id int64) string { return "/admin/imports/" + strconv.FormatInt(id, 10) }

type intake struct {
	name string
	open func() (io.ReadCloser, error)
	keep bool
}

func (s *studio) upload(w http.ResponseWriter, r *http.Request) {
	if r.MultipartForm == nil {
		s.notice(w, r, 400, "Submit the import upload form.")
		return
	}
	mode := r.PostForm.Get("mode")
	if mode != "manual" && mode != "structured" {
		s.notice(w, r, 400, "Choose manual or structured import.")
		return
	}
	files := r.MultipartForm.File["sources"]
	var total int64
	for _, file := range files {
		if file.Size < 0 || file.Size > s.config.MaxUpload {
			s.notice(w, r, 413, "A source file exceeds the upload limit.")
			return
		}
		total += file.Size
	}
	if len(files) > maxFiles || total > 2*s.config.MaxUpload {
		s.notice(w, r, 413, "This batch exceeds the file count or total upload size limit.")
		return
	}
	keep := r.PostForm.Get("retain") == "yes"
	var inputs []intake
	for _, file := range files {
		inputs = append(inputs, intake{name: sourceName(file.Filename), keep: keep, open: func() (io.ReadCloser, error) { return file.Open() }})
	}
	if pasted := r.PostForm.Get("pasted"); strings.TrimSpace(pasted) != "" {
		ext := r.PostForm.Get("pasted_type")
		switch ext {
		case "txt", "md", "json", "yaml", "csv", "html":
		default:
			s.notice(w, r, 400, "Choose a supported clipboard format.")
			return
		}
		if len(pasted) > maxText {
			s.notice(w, r, 413, errTextLimit.Error())
			return
		}
		inputs = append(inputs, intake{name: "Clipboard." + ext, open: func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(pasted)), nil }})
	}
	if len(inputs) == 0 {
		s.notice(w, r, 400, "Add at least one file or paste text.")
		return
	}
	s.runJob(w, r, mode, inputs)
}

func sourceName(name string) string {
	name = path.Base(strings.ReplaceAll(cleanText(name), "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || r == ':' {
			return -1
		}
		return r
	}, name)
	if len(name) > 240 {
		ext := path.Ext(name)
		name = clip(strings.TrimSuffix(name, ext), 120) + clip(ext, 20)
	}
	if name == "." || name == ".." || name == "/" || name == "" {
		return "Unnamed source"
	}
	return name
}

func (s *studio) runJob(w http.ResponseWriter, r *http.Request, mode string, inputs []intake) {
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		s.notice(w, r, 503, "The Studio is processing another import. Try again shortly.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	id, err := s.startJob(ctx, mode)
	if err != nil {
		s.notice(w, r, 500, "Could not start the import.")
		return
	}
	status := "failed"
	defer func() {
		persist, done := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
		defer done()
		_, _ = s.store.DB.ExecContext(persist, "UPDATE import_jobs SET status='failed',updated=? WHERE id=? AND status='processing'", time.Now().Unix(), id)
	}()
	remaining := maxJobChanges
	for _, input := range inputs {
		if ctx.Err() != nil {
			break
		}
		count, ok, err := s.extractSource(ctx, id, mode, input, remaining)
		if err != nil {
			s.notice(w, r, 500, "Could not record import results. Review the job history.")
			return
		}
		remaining -= count
		if ok {
			status = "review"
		}
	}
	persist, done := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
	defer done()
	if _, err := s.store.DB.ExecContext(persist, "UPDATE import_jobs SET status=?,updated=? WHERE id=? AND status='processing'", status, time.Now().Unix(), id); err != nil {
		s.notice(w, r, 500, "Could not finalize the import.")
		return
	}
	http.Redirect(w, r, jobURL(id), http.StatusSeeOther)
}

func (s *studio) startJob(ctx context.Context, mode string) (int64, error) {
	tx, err := s.store.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	now := time.Now().Unix()
	row, err := tx.ExecContext(ctx, "INSERT INTO import_jobs(mode,status,created,updated) VALUES(?,'processing',?,?)", mode, now, now)
	if err != nil {
		return 0, err
	}
	id, err := row.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := content.Audit(ctx, tx, "import.start", strconv.FormatInt(id, 10)); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

func (s *studio) extractSource(ctx context.Context, jobID int64, mode string, input intake, remaining int) (int, bool, error) {
	var result extraction
	var key string
	var problem string
	var data []byte
	file, err := input.open()
	if err == nil {
		data, err = io.ReadAll(io.LimitReader(file, s.config.MaxUpload+1))
		file.Close()
	}
	switch {
	case err != nil:
		problem = "The source file could not be read."
	case int64(len(data)) > s.config.MaxUpload:
		problem = "The source exceeds the file size limit."
	default:
		result, err = parse(ctx, input.name, data, mode == "structured")
		if err != nil {
			problem = err.Error()
		}
		if problem == "" && result.Text == "" {
			problem = "The source has no usable text."
		}
		if problem == "" && mode == "structured" && len(result.Candidates) == 0 {
			problem = "This file has no structured records. Choose manual mapping for this source."
		}
		if problem == "" && len(result.Candidates) > remaining {
			problem = "The job exceeds the 200-proposal limit."
		}
		if input.keep {
			key, err = s.keep(data)
			if err != nil {
				return 0, false, err
			}
		}
	}
	committed := false
	defer func() {
		if !committed && key != "" {
			_ = s.unlink(key)
		}
	}()
	if problem != "" {
		result.Candidates = nil
		result.Text = ""
	}
	var list []change
	resolver := matcher{store: s.store, cache: make(map[string][]draftTarget)}
	for _, c := range result.Candidates {
		proposal, err := resolver.match(ctx, c, 0)
		if err != nil {
			return 0, false, err
		}
		proposal.Evidence = clip(c.Title, 160)
		if summary := clip(c.Summary, 240); summary != "" {
			proposal.Evidence += " — " + summary
		}
		list = append(list, proposal)
	}
	tx, err := s.store.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, err
	}
	defer tx.Rollback()
	row, err := tx.ExecContext(ctx, "INSERT INTO import_sources(job_id,name,storage_key,extracted,problem,created) VALUES(?,?,?,?,?,?)", jobID, input.name, key, result.Text, problem, time.Now().Unix())
	if err != nil {
		return 0, false, err
	}
	sourceID, err := row.LastInsertId()
	if err != nil {
		return 0, false, err
	}
	for _, c := range list {
		err := writeChange(ctx, tx, jobID, sourceID, c)
		if errors.Is(err, errReviewBudget) {
			if _, err := tx.ExecContext(ctx, "DELETE FROM import_changes WHERE job_id=? AND source_id=?", jobID, sourceID); err != nil {
				return 0, false, err
			}
			problem = errReviewBudget.Error()
			if _, err := tx.ExecContext(ctx, "UPDATE import_sources SET problem=?,extracted='' WHERE id=?", problem, sourceID); err != nil {
				return 0, false, err
			}
			list = nil
			break
		}
		if err != nil {
			return 0, false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, false, err
	}
	committed = true
	return len(list), problem == "", nil
}

func (s *studio) keep(data []byte) (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	key := hex.EncodeToString(raw[:])
	f, err := os.OpenFile(filepath.Join(s.dir, key), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	_, err = f.Write(data)
	err = errors.Join(err, f.Sync(), f.Close())
	if err != nil {
		_ = s.unlink(key)
		return "", err
	}
	return key, nil
}

func validKey(key string) bool {
	if len(key) != 32 || key != strings.ToLower(key) {
		return false
	}
	_, err := hex.DecodeString(key)
	return err == nil
}

func (s *studio) unlink(key string) error {
	if !validKey(key) {
		return errors.New("invalid private import identifier")
	}
	err := os.Remove(filepath.Join(s.dir, key))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (s *studio) openPrivate(key string) (*os.File, error) {
	if !validKey(key) {
		return nil, errors.New("invalid private import identifier")
	}
	root, err := os.OpenRoot(s.dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := root.Open(key)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > s.config.MaxUpload {
		f.Close()
		return nil, fmt.Errorf("private import source unavailable")
	}
	return f, nil
}
