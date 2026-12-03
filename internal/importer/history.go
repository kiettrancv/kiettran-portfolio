package importer

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"strconv"
	"time"

	"kiettran.site/portfolio/internal/content"
)

func (s *studio) cancel(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := idValue(r.PathValue("job"))
	tx, err := s.store.DB.BeginTx(ctx, nil)
	if err != nil {
		s.notice(w, r, 500, "Could not cancel the import.")
		return
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, "UPDATE import_jobs SET status='cancelled',updated=? WHERE id=? AND status='review'", time.Now().Unix(), id)
	if err != nil {
		s.notice(w, r, 500, "Could not cancel the import.")
		return
	}
	if count, err := result.RowsAffected(); err != nil || count != 1 {
		s.notice(w, r, 409, "This import is no longer awaiting review.")
		return
	}
	if err := content.Audit(ctx, tx, "import.cancel", strconv.FormatInt(id, 10)); err != nil {
		s.notice(w, r, 500, "Could not record cancellation.")
		return
	}
	if err := tx.Commit(); err != nil {
		s.notice(w, r, 500, "Could not cancel the import.")
		return
	}
	http.Redirect(w, r, jobURL(id), http.StatusSeeOther)
}

func (s *studio) retry(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := idValue(r.PathValue("job"))
	j, err := s.job(ctx, id)
	if err != nil || j.Status == "processing" {
		s.notice(w, r, 409, "This job is unavailable for retry.")
		return
	}
	files, err := s.sources(ctx, id)
	if err != nil {
		s.notice(w, r, 500, "Could not read retained sources.")
		return
	}
	var inputs []intake
	for _, file := range files {
		if file.Key == "" {
			continue
		}
		if j.Status == "review" && file.Problem == "" {
			continue
		}
		inputs = append(inputs, intake{name: file.Name, open: func() (io.ReadCloser, error) { return s.openPrivate(file.Key) }})
	}
	if len(inputs) == 0 {
		s.notice(w, r, 409, "There are no retained files to retry.")
		return
	}
	s.runJob(w, r, j.Mode, inputs)
}

func (s *studio) download(w http.ResponseWriter, r *http.Request) {
	var name, key string
	err := s.store.DB.QueryRowContext(r.Context(), "SELECT name,storage_key FROM import_sources WHERE id=? AND job_id=?", idValue(r.PathValue("source")), idValue(r.PathValue("job"))).Scan(&name, &key)
	if err != nil || key == "" {
		http.NotFound(w, r)
		return
	}
	file, err := s.openPrivate(key)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, name, time.Time{}, file)
}

func (s *studio) removeSource(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, sourceID := idValue(r.PathValue("job")), idValue(r.PathValue("source"))
	if r.PostForm.Get("confirm") != "yes" {
		s.notice(w, r, 400, "Confirm source removal.")
		return
	}
	tx, err := s.store.DB.BeginTx(ctx, nil)
	if err != nil {
		s.notice(w, r, 500, "Could not remove the source.")
		return
	}
	defer tx.Rollback()
	var key string
	if err := tx.QueryRowContext(ctx, `SELECT s.storage_key FROM import_sources s JOIN import_jobs j ON j.id=s.job_id WHERE s.id=? AND s.job_id=? AND j.status<>'processing'`, sourceID, id).Scan(&key); err != nil {
		s.notice(w, r, 404, "This source is unavailable.")
		return
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM import_sources WHERE id=? AND job_id=?", sourceID, id); err != nil {
		s.notice(w, r, 500, "Could not remove the source.")
		return
	}
	if err := content.Audit(ctx, tx, "import.remove_source", strconv.FormatInt(id, 10)); err != nil {
		s.notice(w, r, 500, "Could not record source removal.")
		return
	}
	if err := tx.Commit(); err != nil {
		s.notice(w, r, 500, "Could not remove the source.")
		return
	}
	if key != "" {
		if err := s.unlink(key); err != nil {
			s.notice(w, r, 500, "The source was removed from the Studio. Stored-file cleanup will be retried.")
			return
		}
	}
	http.Redirect(w, r, jobURL(id), http.StatusSeeOther)
}

func (s *studio) deleteJob(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := idValue(r.PathValue("job"))
	if r.PostForm.Get("confirm") != "yes" {
		s.notice(w, r, 400, "Confirm import history removal.")
		return
	}
	tx, err := s.store.DB.BeginTx(ctx, nil)
	if err != nil {
		s.notice(w, r, 500, "Could not remove the job.")
		return
	}
	defer tx.Rollback()
	keys, err := storageKeys(ctx, tx, "SELECT storage_key FROM import_sources WHERE job_id=? AND storage_key<>''", id)
	if err != nil {
		s.notice(w, r, 500, "Could not read the job's retained files.")
		return
	}
	result, err := tx.ExecContext(ctx, "DELETE FROM import_jobs WHERE id=? AND status<>'processing'", id)
	if err != nil {
		s.notice(w, r, 500, "Could not remove the job.")
		return
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		s.notice(w, r, 404, "This job is unavailable.")
		return
	}
	if err := content.Audit(ctx, tx, "import.remove_job", strconv.FormatInt(id, 10)); err != nil {
		s.notice(w, r, 500, "Could not record job removal.")
		return
	}
	if err := tx.Commit(); err != nil {
		s.notice(w, r, 500, "Could not remove the job.")
		return
	}
	if err := s.unlinkAll(keys); err != nil {
		s.notice(w, r, 500, "The job was removed from the Studio. Stored-file cleanup will be retried.")
		return
	}
	http.Redirect(w, r, "/admin/imports", http.StatusSeeOther)
}

func storageKeys(ctx context.Context, db queryer, q string, args ...any) ([]string, error) {
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []string
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		list = append(list, key)
	}
	return list, rows.Err()
}

func (s *studio) unlinkAll(keys []string) error {
	var result error
	for _, key := range keys {
		result = errors.Join(result, s.unlink(key))
	}
	return result
}

func (s *studio) prune(ctx context.Context) error {
	s.maintenance.Lock()
	defer s.maintenance.Unlock()
	now := time.Now()
	if now.Before(s.nextPrune) {
		return nil
	}
	tx, err := s.store.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	staleBefore := now.Add(-s.config.SourceRetention).Unix()
	historyBefore := now.Add(-s.config.HistoryRetention).Unix()
	keys, err := storageKeys(ctx, tx, `SELECT s.storage_key FROM import_sources s JOIN import_jobs j ON j.id=s.job_id
	 WHERE s.storage_key<>'' AND j.status<>'processing' AND (s.created<? OR j.updated<?)`, staleBefore, historyBefore)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM import_sources WHERE created<? AND job_id IN (SELECT id FROM import_jobs WHERE status<>'processing')`, staleBefore); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM import_jobs WHERE status<>'processing' AND updated<?", historyBefore); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if err := s.unlinkAll(keys); err != nil {
		return err
	}
	if err := s.cleanOrphans(ctx, now); err != nil {
		return err
	}
	s.nextPrune = now.Add(time.Hour)
	return nil
}

func (s *studio) cleanOrphans(ctx context.Context, now time.Time) error {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !validKey(entry.Name()) || !entry.Type().IsRegular() {
			continue
		}
		info, err := entry.Info()
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if now.Sub(info.ModTime()) < time.Hour {
			continue
		}
		var present int
		err = s.store.DB.QueryRowContext(ctx, "SELECT 1 FROM import_sources WHERE storage_key=?", entry.Name()).Scan(&present)
		if err == nil {
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err := s.unlink(entry.Name()); err != nil {
			return err
		}
	}
	return nil
}
