package importer

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"kiettran.site/portfolio/internal/content"
)

type change struct {
	ID, SourceID             int64
	State, Warning, Evidence string
	Candidate                Candidate
	Before, After            content.Record
}

const overlapWarning = "Another proposal targets this draft. Reject one proposal or edit the target, then compare again."
const maxReviewBytes = 12 << 20

var errReviewBudget = errors.New("The combined review exceeds 12 MiB. Split the source into smaller jobs.")

type matcher struct {
	store *content.Store
	cache map[string][]draftTarget
}

type draftTarget struct {
	ID          int64
	Slug, Title string
	Archived    bool
}

func importTargets(ctx context.Context, db *sql.DB, kind string) ([]draftTarget, error) {
	rows, err := db.QueryContext(ctx, `SELECT id, slug, title, archived FROM records
	 WHERE kind=? AND locale='en' ORDER BY archived, position, id LIMIT 2000`, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []draftTarget
	for rows.Next() {
		var target draftTarget
		if err := rows.Scan(&target.ID, &target.Slug, &target.Title, &target.Archived); err != nil {
			return nil, err
		}
		out = append(out, target)
	}
	return out, rows.Err()
}

func (m matcher) targets(ctx context.Context, kind string) ([]draftTarget, error) {
	if records, ok := m.cache[kind]; ok {
		return records, nil
	}
	records, err := importTargets(ctx, m.store.DB, kind)
	if err == nil {
		m.cache[kind] = records
	}
	return records, err
}

func (m matcher) match(ctx context.Context, c Candidate, target int64) (change, error) {
	c.Kind = strings.ToLower(strings.TrimSpace(c.Kind))
	c.Title = strings.Join(strings.Fields(c.Title), " ")
	c.Slug = strings.TrimSpace(c.Slug)
	kind, ok := content.Kind(c.Kind)
	result := change{Candidate: c, State: "conflict"}
	if !ok || c.Title == "" {
		result.Warning = "Choose a supported content type and enter a title."
		return result, nil
	}
	allowed := make(map[string]content.FieldDef, len(kind.Fields))
	for _, field := range kind.Fields {
		allowed[field.Key] = field
	}
	for key := range c.Fields {
		if _, ok := allowed[key]; !ok {
			result.Warning = "A proposed field is unavailable for this content type. Review the editable values."
			return result, nil
		}
	}
	drafts, err := m.targets(ctx, c.Kind)
	if err != nil {
		return result, err
	}
	var matchID int64
	var matches []int64
	slug := content.Slug(c.Slug)
	if slug == "" {
		slug = content.Slug(canonicalName(c.Kind, c.Title))
	}
	for _, d := range drafts {
		if d.Slug == slug || nameKey(c.Kind, d.Title) == nameKey(c.Kind, c.Title) {
			matches = append(matches, d.ID)
		}
	}
	switch {
	case target != 0:
		matchID = target
	case target == 0 && len(matches) > 1:
		result.Warning = "More than one draft matches this title or slug. Choose the target explicitly."
		return result, nil
	case target == 0 && len(matches) == 1:
		matchID = matches[0]
	}
	var before content.Record
	if matchID != 0 {
		before, err = m.store.Draft(ctx, matchID)
		if errors.Is(err, content.ErrMissing) || (err == nil && (before.Kind != c.Kind || before.Locale != "en" || (target != 0 && before.Archived))) {
			result.Warning = "The chosen draft is unavailable. Choose an active English draft."
			return result, nil
		}
		if err != nil {
			return result, err
		}
		if before.Archived {
			result.Warning = "Restore the matching archived record in the CMS before importing this update."
			return result, nil
		}
	}
	result.Before = before
	after := before
	after.Title = canonicalName(c.Kind, c.Title)
	after.Fields = maps.Clone(before.Fields)
	if after.Fields == nil {
		after.Fields = make(map[string]string)
	}
	if before.ID == 0 {
		after.Kind, after.Locale, after.Enabled = c.Kind, "en", true
		after.Slug = slug
	} else if nameKey(c.Kind, before.Title) == nameKey(c.Kind, c.Title) {
		after.Title = before.Title
	}
	if c.Slug != "" {
		after.Slug = slug
	}
	if c.Summary != "" {
		after.Summary = cleanText(c.Summary)
	}
	if c.Body != "" {
		after.Body = cleanText(c.Body)
	}
	for key, value := range c.Fields {
		v := normalizeField(allowed[key], value)
		if v != "" {
			after.Fields[key] = v
		}
	}
	if err := content.Normalize(&after); err != nil {
		result.Warning = err.Error()
		return result, nil
	}
	for _, d := range drafts {
		if d.ID != after.ID && d.Slug == after.Slug {
			result.Warning = "This slug belongs to another draft. Choose a unique slug."
			return result, nil
		}
	}
	result.After = after
	result.State = "new"
	if before.ID != 0 {
		result.State = "update"
		if sameDraft(before, after) {
			result.State = "duplicate"
		}
	}
	return result, nil
}

func sameDraft(a, b content.Record) bool {
	return a.Title == b.Title && a.Slug == b.Slug && a.Summary == b.Summary && a.Body == b.Body && maps.Equal(a.Fields, b.Fields)
}

func nameKey(kind, name string) string {
	return strings.ToLower(strings.Join(strings.Fields(canonicalName(kind, name)), " "))
}

func canonicalName(kind, name string) string {
	if kind == "skills" {
		switch strings.ToLower(strings.Join(strings.Fields(name), " ")) {
		case "docker", "docker engine":
			return "Docker"
		case "gitlab", "git lab":
			return "GitLab"
		case "nginx", "ngin x":
			return "Nginx"
		case "mysql", "my sql":
			return "MySQL"
		case "ci/cd", "cicd", "ci cd":
			return "CI/CD"
		}
	}
	return name
}

func normalizeField(field content.FieldDef, value string) string {
	value = cleanText(value)
	switch field.Type {
	case "date":
		for _, layout := range []string{"2006/01/02", "2006/1/2", "2006-1-2"} {
			if v, err := time.Parse(layout, value); err == nil {
				return v.Format(time.DateOnly)
			}
		}
	case "url", "link":
		if u, err := url.Parse(value); err == nil && u.Host != "" {
			u.Host = strings.ToLower(u.Host)
			return u.String()
		}
	}
	if field.Key == "category" {
		return strings.Join(strings.Fields(value), " ")
	}
	return value
}

func clip(s string, limit int) string {
	for i := range s {
		if limit == 0 {
			return s[:i]
		}
		limit--
	}
	return s
}

type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func readChanges(ctx context.Context, db queryer, id int64) ([]change, error) {
	rows, err := db.QueryContext(ctx, `SELECT id,source_id,state,proposal,current_record,proposed_record,warning,evidence FROM import_changes WHERE job_id=? ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var changes []change
	for rows.Next() {
		var c change
		var candidate, before, after string
		if err := rows.Scan(&c.ID, &c.SourceID, &c.State, &candidate, &before, &after, &c.Warning, &c.Evidence); err != nil {
			return nil, err
		}
		if err := errors.Join(json.Unmarshal([]byte(candidate), &c.Candidate), json.Unmarshal([]byte(before), &c.Before), json.Unmarshal([]byte(after), &c.After)); err != nil {
			return nil, err
		}
		changes = append(changes, c)
	}
	flagOverlappingChanges(changes)
	return changes, rows.Err()
}

func flagOverlappingChanges(changes []change) {
	for i := range changes {
		a := &changes[i]
		if !comparesTarget(*a) {
			continue
		}
		for j := i + 1; j < len(changes); j++ {
			b := &changes[j]
			if !comparesTarget(*b) || a.After.Kind != b.After.Kind {
				continue
			}
			sameTarget := a.After.Slug == b.After.Slug || (a.After.ID != 0 && a.After.ID == b.After.ID)
			if sameTarget && !sameDraft(a.After, b.After) {
				a.State, a.Warning = "conflict", overlapWarning
				b.State, b.Warning = "conflict", overlapWarning
			}
		}
	}
}

func comparesTarget(c change) bool {
	return c.After.Kind != "" && (c.State == "new" || c.State == "update" || c.State == "conflict")
}

func writeChange(ctx context.Context, tx *sql.Tx, jobID, sourceID int64, c change) error {
	if err := classifyOverlap(ctx, tx, jobID, &c); err != nil {
		return err
	}
	candidate, err := json.Marshal(c.Candidate)
	if err != nil {
		return err
	}
	before, err := json.Marshal(c.Before)
	if err != nil {
		return err
	}
	after, err := json.Marshal(c.After)
	if err != nil {
		return err
	}
	if c.State != "applied" && c.State != "rejected" {
		var saved int
		err := tx.QueryRowContext(ctx, `SELECT coalesce(sum(length(CAST(proposal AS BLOB)) +
		  length(CAST(current_record AS BLOB)) + length(CAST(proposed_record AS BLOB))),0)
		  FROM import_changes WHERE job_id=? AND id<>?`, jobID, c.ID).Scan(&saved)
		if err != nil {
			return err
		}
		if saved+len(candidate)+len(before)+len(after) > maxReviewBytes {
			return errReviewBudget
		}
	}
	if c.ID == 0 {
		_, err = tx.ExecContext(ctx, `INSERT INTO import_changes(job_id,source_id,state,proposal,current_record,proposed_record,warning,evidence)
		 VALUES(?,?,?,?,?,?,?,?)`, jobID, sourceID, c.State, string(candidate), string(before), string(after), c.Warning, c.Evidence)
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE import_changes SET state=?,proposal=?,current_record=?,proposed_record=?,warning=? WHERE id=? AND job_id=? AND source_id=?`,
			c.State, string(candidate), string(before), string(after), c.Warning, c.ID, jobID, sourceID)
	}
	return err
}

func classifyOverlap(ctx context.Context, tx *sql.Tx, jobID int64, c *change) error {
	if c.State != "new" && c.State != "update" {
		return nil
	}
	const sameTarget = `job_id=? AND id<>?
	 AND json_extract(proposed_record,'$.Kind')=?
	 AND (json_extract(proposed_record,'$.Slug')=? OR (?<>0 AND json_extract(proposed_record,'$.ID')=?))`
	args := []any{jobID, c.ID, c.After.Kind, c.After.Slug, c.After.ID, c.After.ID}
	rows, err := tx.QueryContext(ctx, `SELECT state, proposed_record FROM import_changes
	 WHERE state IN ('new','update','conflict') AND `+sameTarget, args...)
	if err != nil {
		return err
	}
	var duplicate, conflict bool
	for rows.Next() {
		var state, payload string
		if err := rows.Scan(&state, &payload); err != nil {
			rows.Close()
			return err
		}
		var other content.Record
		if err := json.Unmarshal([]byte(payload), &other); err != nil {
			rows.Close()
			return err
		}
		if sameDraft(other, c.After) {
			duplicate = duplicate || state == "new" || state == "update"
		} else {
			conflict = true
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	if conflict {
		c.State = "conflict"
		c.Warning = overlapWarning
		return nil
	}
	if duplicate {
		c.State = "duplicate"
		c.Warning = "This job already contains the same change."
	}
	return nil
}

func (s *studio) saveProposal(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := idValue(r.PathValue("job"))
	changeID := idValue(r.PostForm.Get("proposal"))
	sourceID := idValue(r.PostForm.Get("source"))
	key := strings.TrimSpace(r.PostForm.Get("kind"))
	kind, ok := content.Kind(key)
	if !ok {
		s.notice(w, r, 400, "Choose a supported content type.")
		return
	}
	c := Candidate{Kind: key, Title: r.PostForm.Get("title"), Slug: r.PostForm.Get("slug"), Summary: r.PostForm.Get("summary"), Body: r.PostForm.Get("body"), Fields: make(map[string]string)}
	for _, f := range kind.Fields {
		if v := r.PostForm.Get("field." + f.Key); v != "" {
			c.Fields[f.Key] = v
		}
	}
	if len(c.Title) > 640 || len(c.Summary) > 2400 || len(c.Body) > 96000 {
		s.notice(w, r, 400, "The title, summary or body is too long.")
		return
	}
	resolver := matcher{store: s.store, cache: make(map[string][]draftTarget)}
	proposal, err := resolver.match(ctx, c, idValue(r.PostForm.Get("target")))
	if err != nil {
		s.notice(w, r, 500, "Could not compare the proposal.")
		return
	}
	proposal.ID = changeID
	tx, err := s.store.DB.BeginTx(ctx, nil)
	if err != nil {
		s.notice(w, r, 500, "Could not save the proposal.")
		return
	}
	defer tx.Rollback()
	var state, excerpt string
	if err := tx.QueryRowContext(ctx, `SELECT j.status,substr(s.extracted,1,400) FROM import_jobs j JOIN import_sources s ON s.job_id=j.id WHERE j.id=? AND s.id=? AND s.problem=''`, id, sourceID).Scan(&state, &excerpt); err != nil || state != "review" {
		s.notice(w, r, 409, "This source is no longer available for review.")
		return
	}
	proposal.Evidence = excerpt
	if changeID != 0 {
		if err := tx.QueryRowContext(ctx, "SELECT evidence FROM import_changes WHERE id=? AND job_id=? AND source_id=?", changeID, id, sourceID).Scan(&proposal.Evidence); err != nil {
			s.notice(w, r, 404, "The proposal is unavailable.")
			return
		}
	} else {
		var count int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM import_changes WHERE job_id=?", id).Scan(&count); err != nil || count >= maxJobChanges {
			s.notice(w, r, 409, "The job reached its proposal limit.")
			return
		}
	}
	if err := writeChange(ctx, tx, id, sourceID, proposal); err != nil {
		if errors.Is(err, errReviewBudget) {
			s.notice(w, r, http.StatusRequestEntityTooLarge, errReviewBudget.Error())
			return
		}
		s.notice(w, r, 500, "Could not save the proposal.")
		return
	}
	if _, err := tx.ExecContext(ctx, "UPDATE import_jobs SET updated=? WHERE id=?", time.Now().Unix(), id); err != nil {
		s.notice(w, r, 500, "Could not update the review history.")
		return
	}
	if err := tx.Commit(); err != nil {
		s.notice(w, r, 500, "Could not save the proposal.")
		return
	}
	http.Redirect(w, r, jobURL(id), http.StatusSeeOther)
}

func (s *studio) reject(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := idValue(r.PathValue("job"))
	proposal := idValue(r.PostForm.Get("proposal"))
	tx, err := s.store.DB.BeginTx(ctx, nil)
	if err != nil {
		s.notice(w, r, 500, "Could not reject the proposal.")
		return
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `UPDATE import_changes SET state='rejected' WHERE job_id=? AND id=?
	 AND state<>'rejected' AND EXISTS(SELECT 1 FROM import_jobs WHERE id=? AND status='review')`, id, proposal, id)
	if err != nil {
		s.notice(w, r, 500, "Could not reject the proposal.")
		return
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		s.notice(w, r, 409, "The proposal is unavailable for review.")
		return
	}
	if _, err := tx.ExecContext(ctx, "UPDATE import_jobs SET updated=? WHERE id=?", time.Now().Unix(), id); err != nil {
		s.notice(w, r, 500, "Could not update the review history.")
		return
	}
	if err := content.Audit(ctx, tx, "import.reject", strconv.FormatInt(id, 10)); err != nil {
		s.notice(w, r, 500, "Could not record rejection.")
		return
	}
	if err := tx.Commit(); err != nil {
		s.notice(w, r, 500, "Could not reject the proposal.")
		return
	}
	http.Redirect(w, r, jobURL(id), http.StatusSeeOther)
}

func (s *studio) apply(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := idValue(r.PathValue("job"))
	selected := make(map[int64]bool)
	for _, id := range r.PostForm["changes"] {
		selected[idValue(id)] = true
		if len(selected) > maxJobChanges {
			s.notice(w, r, 400, "Select fewer proposals.")
			return
		}
	}
	all := r.PostForm.Get("batch") == "all"
	if !all && len(selected) == 0 {
		s.notice(w, r, 400, "Select at least one eligible proposal.")
		return
	}
	tx, err := s.store.DB.BeginTx(ctx, nil)
	if err != nil {
		s.notice(w, r, 500, "Could not open the draft transaction.")
		return
	}
	defer tx.Rollback()
	var state string
	if err := tx.QueryRowContext(ctx, "SELECT status FROM import_jobs WHERE id=?", id).Scan(&state); err != nil || state != "review" {
		s.notice(w, r, 409, "This import is no longer awaiting review.")
		return
	}
	changes, err := readChanges(ctx, tx, id)
	if err != nil {
		s.notice(w, r, 500, "Could not read proposals.")
		return
	}
	applied := 0
	for _, c := range changes {
		if c.State != "new" && c.State != "update" {
			continue
		}
		if all || selected[c.ID] {
			draft, err := s.store.SaveTx(ctx, tx, c.After)
			if err != nil {
				s.notice(w, r, 409, "A selected draft changed or references unavailable data. Edit the proposal to refresh its comparison and try again.")
				return
			}
			c.After = draft
			c.State = "applied"
			applied++
			delete(selected, c.ID)
		} else {
			c.State = "rejected"
		}
		if err := writeChange(ctx, tx, id, c.SourceID, c); err != nil {
			s.notice(w, r, 500, "Could not record draft application.")
			return
		}
	}
	if applied == 0 || (!all && len(selected) > 0) {
		s.notice(w, r, 409, "One or more selected proposals are unavailable.")
		return
	}
	if _, err := tx.ExecContext(ctx, "UPDATE import_jobs SET status='applied',updated=? WHERE id=?", time.Now().Unix(), id); err != nil {
		s.notice(w, r, 500, "Could not record draft application.")
		return
	}
	if err := content.Audit(ctx, tx, "import.apply", strconv.FormatInt(id, 10)); err != nil {
		s.notice(w, r, 500, "Could not record draft application.")
		return
	}
	if err := tx.Commit(); err != nil {
		s.notice(w, r, 500, "Could not commit the draft changes.")
		return
	}
	http.Redirect(w, r, jobURL(id), http.StatusSeeOther)
}
