package content

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type Record struct {
	ID, Version, PublishedVersion            int64
	Kind, Slug, Locale, Title, Summary, Body string
	Position                                 int
	Featured, Enabled, Archived, Published   bool
	Updated                                  time.Time
	Fields                                   map[string]string
}

type Store struct{ DB *sql.DB }

type Revision struct {
	ID, RecordID, Version int64
	Reason, Title, Kind   string
	Created               time.Time
}

type executor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func Audit(ctx context.Context, db executor, action, target string) error {
	_, err := db.ExecContext(ctx, "INSERT INTO audit_logs(action,target,created) VALUES(?,?,?)", action, target, time.Now().Unix())
	return err
}

func hitMissing(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrMissing
	}
	return err
}

type scanner interface{ Scan(...any) error }
type queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func scanned(row scanner) (Record, error) {
	var rec Record
	var payload string
	var published int64
	if err := row.Scan(&payload, &published); err != nil {
		return rec, hitMissing(err)
	}
	err := json.Unmarshal([]byte(payload), &rec)
	rec.Published, rec.PublishedVersion = published > 0, published
	return rec, err
}

func readDraft(ctx context.Context, db queryer, id int64) (Record, error) {
	return scanned(db.QueryRowContext(ctx, `SELECT d.payload, coalesce(p.version,0) FROM records d
		LEFT JOIN published_snapshots p ON p.record_id=d.id WHERE d.id=?`, id))
}

func (s *Store) Draft(ctx context.Context, id int64) (Record, error) {
	return readDraft(ctx, s.DB, id)
}

func (s *Store) Drafts(ctx context.Context, kind string) ([]Record, error) {
	q := `SELECT d.payload, coalesce(p.version,0) FROM records d
		LEFT JOIN published_snapshots p ON p.record_id=d.id WHERE d.kind=?
		ORDER BY d.archived,d.position,d.id LIMIT 2000`
	return s.list(ctx, q, kind)
}

func (s *Store) Public(ctx context.Context, kind string) ([]Record, error) {
	return s.list(ctx, `SELECT payload,version FROM published_snapshots WHERE kind=? AND locale='en'
		ORDER BY position,record_id LIMIT 2000`, kind)
}

func (s *Store) PublicTop(ctx context.Context, kind string, featured bool, limit int) ([]Record, error) {
	return s.list(ctx, `SELECT payload,version FROM published_snapshots WHERE kind=? AND locale='en'
		AND (NOT ? OR json_extract(payload,'$.Featured')=1) ORDER BY position,record_id LIMIT ?`, kind, featured, limit)
}

func (s *Store) PublicByID(ctx context.Context, kind string, id int64) (Record, error) {
	return scanned(s.DB.QueryRowContext(ctx, `SELECT payload,version FROM published_snapshots
		WHERE kind=? AND locale='en' AND record_id=?`, kind, id))
}

func (s *Store) CurrentResume(ctx context.Context) (Record, error) {
	return scanned(s.DB.QueryRowContext(ctx, `SELECT payload,version FROM published_snapshots
		WHERE kind='resume' AND locale='en' AND json_extract(payload,'$.Fields.current')='true'
		ORDER BY position,record_id LIMIT 1`))
}

// PublicIndex returns identifiers and titles without loading Markdown or media fields.
func (s *Store) PublicIndex(ctx context.Context, kind string) ([]Record, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT record_id,kind,slug,json_extract(payload,'$.Title'),published
		FROM published_snapshots WHERE kind=? AND locale='en' ORDER BY position,record_id LIMIT 2000`, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var entries []Record
	for rows.Next() {
		var entry Record
		var published int64
		if err := rows.Scan(&entry.ID, &entry.Kind, &entry.Slug, &entry.Title, &published); err != nil {
			return nil, err
		}
		entry.Updated = time.Unix(published, 0).UTC()
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

func (s *Store) PublicOne(ctx context.Context, kind, slug string) (Record, error) {
	return scanned(s.DB.QueryRowContext(ctx, `SELECT payload,version FROM published_snapshots WHERE kind=? AND locale='en' AND slug=?`, kind, slug))
}

func (s *Store) list(ctx context.Context, q string, args ...any) ([]Record, error) {
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Record
	for rows.Next() {
		rec, err := scanned(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (s *Store) Save(ctx context.Context, rec Record) (Record, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Record{}, err
	}
	defer tx.Rollback()
	result, err := s.SaveTx(ctx, tx, rec)
	if err != nil {
		return Record{}, err
	}
	return result, tx.Commit()
}

func (s *Store) SaveTx(ctx context.Context, tx *sql.Tx, rec Record) (Record, error) {
	return s.save(ctx, tx, rec, "edit")
}

func (s *Store) save(ctx context.Context, tx *sql.Tx, rec Record, reason string) (Record, error) {
	if err := Normalize(&rec); err != nil {
		return rec, err
	}
	if rec.ID != 0 {
		previous, err := readDraft(ctx, tx, rec.ID)
		if err != nil {
			return rec, err
		}
		if previous.Kind != rec.Kind || previous.Version != rec.Version {
			return rec, ErrConflict
		}
		if err := retainRevision(ctx, tx, previous, reason); err != nil {
			return rec, err
		}
		rec.Published = previous.Published
		rec.PublishedVersion = previous.PublishedVersion
	} else {
		rec.Version = 0
		rec.Archived, rec.Published = false, false
	}
	var occupied int64
	err := tx.QueryRowContext(ctx, "SELECT id FROM records WHERE kind=? AND locale=? AND slug=? AND id<>?", rec.Kind, rec.Locale, rec.Slug, rec.ID).Scan(&occupied)
	if err == nil {
		return rec, fmt.Errorf("A record already uses this slug and language.")
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return rec, err
	}
	rec.Version++
	rec.Updated = time.Now().UTC()
	now := rec.Updated.Unix()
	if rec.ID == 0 {
		row, err := tx.ExecContext(ctx, `INSERT INTO records(kind,slug,locale,title,position,featured,enabled,archived,version,payload,created,updated)
			VALUES(?,?,?,?,?,?,?,?,?,'{}',?,?)`, rec.Kind, rec.Slug, rec.Locale, rec.Title, rec.Position, rec.Featured, rec.Enabled, rec.Archived, rec.Version, now, now)
		if err != nil {
			return rec, err
		}
		rec.ID, err = row.LastInsertId()
		if err != nil {
			return rec, err
		}
	}
	payload, err := json.Marshal(rec)
	if err != nil {
		return rec, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE records SET slug=?,locale=?,title=?,position=?,featured=?,enabled=?,archived=?,version=?,payload=?,updated=? WHERE id=?`,
		rec.Slug, rec.Locale, rec.Title, rec.Position, rec.Featured, rec.Enabled, rec.Archived, rec.Version, string(payload), now, rec.ID)
	if err != nil {
		return rec, err
	}
	if err := syncRefs(ctx, tx, rec, "draft"); err != nil {
		return rec, err
	}
	return rec, Audit(ctx, tx, "content."+reason, strconv.FormatInt(rec.ID, 10))
}

func retainRevision(ctx context.Context, tx *sql.Tx, rec Record, reason string) error {
	payload, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO content_revisions(record_id,version,reason,payload,created)
		VALUES(?,?,?,?,?)`, rec.ID, rec.Version, reason, string(payload), time.Now().Unix()); err != nil {
		return err
	}
	return syncRefs(ctx, tx, rec, "revision")
}

func syncRefs(ctx context.Context, tx *sql.Tx, rec Record, scope string) error {
	if scope != "revision" {
		if _, err := tx.ExecContext(ctx, "DELETE FROM record_media WHERE record_id=? AND scope=?", rec.ID, scope); err != nil {
			return err
		}
	}
	if scope == "draft" {
		if _, err := tx.ExecContext(ctx, "DELETE FROM record_links WHERE record_id=?", rec.ID); err != nil {
			return err
		}
	}
	if rec.Archived && scope == "draft" {
		return nil
	}
	kind, _ := Kind(rec.Kind)
	for _, f := range kind.Fields {
		for _, value := range uniqueCSV(rec.Fields[f.Key]) {
			if f.Type == "image" || f.Type == "images" || f.Type == "pdf" {
				var mime string
				var public bool
				err := tx.QueryRowContext(ctx, "SELECT mime,public FROM media_assets WHERE id=?", value).Scan(&mime, &public)
				if errors.Is(err, sql.ErrNoRows) {
					return fmt.Errorf("%s references an unavailable file.", f.Label)
				}
				if err != nil {
					return err
				}
				if f.Type == "pdf" && mime != "application/pdf" || f.Type != "pdf" && !strings.HasPrefix(mime, "image/") {
					return fmt.Errorf("%s references the wrong file type.", f.Label)
				}
				if scope == "published" && !public {
					return fmt.Errorf("Approve the file in Media before publishing %s.", f.Label)
				}
				if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO record_media VALUES(?,?,?)", rec.ID, value, scope); err != nil {
					return err
				}
			}
			if scope == "draft" && isRelationship(f.Type) {
				var id int64
				err := tx.QueryRowContext(ctx, "SELECT id FROM records WHERE id=? AND kind=? AND id<>?", value, f.Type, rec.ID).Scan(&id)
				if errors.Is(err, sql.ErrNoRows) {
					return fmt.Errorf("%s includes an unavailable or unrelated record.", f.Label)
				}
				if err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, "INSERT INTO record_links VALUES(?,?,?)", rec.ID, id, f.Key); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (s *Store) SetPublication(ctx context.Context, id, version int64, publish bool) error {
	return s.SetPublications(ctx, "", []Publication{{ID: id, Version: version}}, publish)
}

type Publication struct{ ID, Version int64 }

// MaxPublicationEntries limits the number of records in one publication transaction.
const MaxPublicationEntries = 50

func (s *Store) SetPublications(ctx context.Context, kind string, entries []Publication, publish bool) error {
	if len(entries) == 0 || len(entries) > MaxPublicationEntries {
		return fmt.Errorf("Select between 1 and %d records.", MaxPublicationEntries)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	seen := make(map[int64]bool, len(entries))
	for _, entry := range entries {
		if seen[entry.ID] {
			return fmt.Errorf("A selected record was repeated.")
		}
		seen[entry.ID] = true
		if err := setPublication(ctx, tx, kind, entry, publish); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func setPublication(ctx context.Context, tx *sql.Tx, kind string, entry Publication, publish bool) error {
	id := entry.ID
	rec, err := readDraft(ctx, tx, id)
	if err != nil {
		return err
	}
	if kind != "" && rec.Kind != kind {
		return ErrMissing
	}
	if rec.Version != entry.Version {
		return ErrConflict
	}
	if rec.Archived && publish {
		return fmt.Errorf("Restore the archived record before publishing it.")
	}
	action := "unpublish"
	if publish {
		action = "publish"
	}
	if err := retainRevision(ctx, tx, rec, action); err != nil {
		return err
	}
	if err := clearPublication(ctx, tx, id); err != nil {
		return err
	}
	if publish && (rec.Enabled || rec.Kind == "sections" || rec.Kind == "navigation") {
		if err := publishSnapshot(ctx, tx, rec); err != nil {
			return err
		}
	}
	return Audit(ctx, tx, "content."+action, strconv.FormatInt(id, 10))
}

func publishSnapshot(ctx context.Context, tx *sql.Tx, rec Record) error {
	if rec.Kind == "profile" {
		if rec.Fields["show_email"] != "true" {
			delete(rec.Fields, "email")
		}
		if rec.Fields["show_phone"] != "true" {
			delete(rec.Fields, "phone")
		}
	}
	if rec.Kind == "education" {
		if rec.Fields["show_gpa"] != "true" {
			delete(rec.Fields, "gpa")
		}
		for _, field := range []string{"school", "degree", "major", "start_date", "end_date", "scholarships", "coursework", "academic_projects"} {
			if rec.Fields["hide_"+field] == "true" {
				delete(rec.Fields, field)
			}
		}
		if rec.Fields["hide_dates"] == "true" {
			delete(rec.Fields, "start_date")
			delete(rec.Fields, "end_date")
		}
	}
	if rec.Kind == "resume" && rec.Fields["current"] == "true" {
		const previous = `SELECT record_id FROM published_snapshots WHERE kind='resume' AND locale=? AND record_id<>?
			AND json_extract(payload,'$.Fields.current')='true'`
		if _, err := tx.ExecContext(ctx, "DELETE FROM record_media WHERE scope='published' AND record_id IN ("+previous+")", rec.Locale, rec.ID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM published_snapshots WHERE record_id IN ("+previous+")", rec.Locale, rec.ID); err != nil {
			return err
		}
	}
	if err := syncRefs(ctx, tx, rec, "published"); err != nil {
		return err
	}
	rec.Updated = time.Now().UTC()
	payload, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO published_snapshots(record_id,kind,slug,locale,position,version,payload,published)
		VALUES(?,?,?,?,?,?,?,?)`, rec.ID, rec.Kind, rec.Slug, rec.Locale, rec.Position, rec.Version, string(payload), rec.Updated.Unix())
	return err
}

func clearPublication(ctx context.Context, tx *sql.Tx, id int64) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM record_media WHERE record_id=? AND scope='published'", id); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "DELETE FROM published_snapshots WHERE record_id=?", id)
	return err
}

func (s *Store) Archive(ctx context.Context, id, version int64) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rec, err := readDraft(ctx, tx, id)
	if err != nil {
		return err
	}
	if rec.Version != version {
		return ErrConflict
	}
	rec.Archived = true
	if _, err := s.save(ctx, tx, rec, "archive"); err != nil {
		return err
	}
	if err := clearPublication(ctx, tx, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) Revisions(ctx context.Context, id int64) ([]Revision, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id,record_id,version,reason,created,
		json_extract(payload,'$.Title'), json_extract(payload,'$.Kind')
		FROM content_revisions WHERE (?=0 OR record_id=?) ORDER BY id DESC LIMIT 100`, id, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Revision
	for rows.Next() {
		var v Revision
		var created int64
		if err := rows.Scan(&v.ID, &v.RecordID, &v.Version, &v.Reason, &created, &v.Title, &v.Kind); err != nil {
			return nil, err
		}
		v.Created = time.Unix(created, 0).UTC()
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) Revision(ctx context.Context, id int64) (Record, error) {
	return scanned(s.DB.QueryRowContext(ctx, "SELECT payload,0 FROM content_revisions WHERE id=?", id))
}

func (s *Store) Restore(ctx context.Context, revision, version int64) (Record, error) {
	rec, err := s.Revision(ctx, revision)
	if err != nil {
		return rec, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return rec, err
	}
	defer tx.Rollback()
	rec.Version = version
	rec.Archived = false
	rec, err = s.save(ctx, tx, rec, "restore")
	if err != nil {
		return rec, err
	}
	return rec, tx.Commit()
}

func (s *Store) Duplicate(ctx context.Context, id int64) (Record, error) {
	rec, err := s.Draft(ctx, id)
	if err != nil {
		return rec, err
	}
	rec.ID = 0
	rec.Title = strings.TrimSpace(rec.Title) + " (copy)"
	stem := strings.Trim(strings.ToLower(rec.Slug), "-")
	if len(stem) > 66 {
		stem = strings.TrimRight(stem[:66], "-")
	}
	rec.Slug = stem + "-copy-" + strconv.FormatInt(time.Now().UnixMilli(), 36)
	return s.Save(ctx, rec)
}
