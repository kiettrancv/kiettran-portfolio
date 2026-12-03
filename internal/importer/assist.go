package importer

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"

	"kiettran.site/portfolio/internal/content"
)

var assistTemplate = template.Must(template.New("assist").Parse(`
<section class="panel">
  <h2>Review text before sending</h2>
  <p>The recipient is <strong>{{.Recipient}}</strong>. Edit the text below to exclude any sensitive or irrelevant material. The approved text is saved privately with this import according to the Studio retention settings.</p>
  {{with .Error}}<p class="notice error" role="alert">{{.}}</p>{{end}}
  <form method="post" action="/admin/imports/assist">
    <input type="hidden" name="csrf" value="{{.CSRF}}">
    <label for="reviewed-text">Text approved for review</label>
    <textarea required rows="12" id="reviewed-text" name="reviewed" maxlength="32000">{{.Text}}</textarea>
    <label class="checkbox"><input type="checkbox" name="consent" value="yes" required> Send the text shown above to {{.Recipient}}</label>
    <button type="submit" class="button primary">Send and generate proposals</button>
    <a href="/admin/imports">Return to Import Studio</a>
  </form>
</section>`))

func (s *studio) registerAssist(mux *http.ServeMux) {
	if s.config.AI == nil {
		return
	}
	mux.HandleFunc("GET /admin/imports/assist", s.assistForm)
	mux.HandleFunc("POST /admin/imports/assist", s.assist)
}

func (s *studio) assistForm(w http.ResponseWriter, r *http.Request) {
	var excerpt string
	jobID, sourceID := idValue(r.URL.Query().Get("job")), idValue(r.URL.Query().Get("source"))
	if jobID > 0 && sourceID > 0 {
		err := s.store.DB.QueryRowContext(r.Context(), "SELECT extracted FROM import_sources WHERE id=? AND job_id=?", sourceID, jobID).Scan(&excerpt)
		if err != nil {
			s.notice(w, r, http.StatusNotFound, "The extracted source is unavailable.")
			return
		}
	}
	s.renderAssist(w, r, http.StatusOK, excerpt, "")
}

func (s *studio) renderAssist(w http.ResponseWriter, r *http.Request, status int, excerpt, message string) {
	if len(excerpt) > 32000 {
		excerpt = ""
		message = "The source exceeds the review field limit. Paste a relevant excerpt."
	}
	var buf bytes.Buffer
	err := assistTemplate.Execute(&buf, struct{ Recipient, Text, Error, CSRF string }{s.config.AI.Recipient(), excerpt, message, s.csrf(r)})
	if err != nil {
		http.Error(w, "Could not render AI review.", http.StatusInternalServerError)
		return
	}
	s.render(w, r, status, "AI-assisted import", template.HTML(buf.String()))
}

func (s *studio) assist(w http.ResponseWriter, r *http.Request) {
	reviewed := strings.TrimSpace(r.PostForm.Get("reviewed"))
	if r.PostForm.Get("consent") != "yes" || reviewed == "" {
		s.renderAssist(w, r, http.StatusBadRequest, reviewed, "Review the text and approve the transfer first.")
		return
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		s.renderAssist(w, r, http.StatusServiceUnavailable, reviewed, "The Studio is processing another import.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 65*time.Second)
	defer cancel()
	if err := content.Audit(ctx, s.store.DB, "import.ai_requested", "provider"); err != nil {
		s.notice(w, r, http.StatusInternalServerError, "Could not record transfer approval.")
		return
	}
	candidates, err := s.config.AI.Suggest(ctx, reviewed)
	if err != nil {
		s.renderAssist(w, r, http.StatusUnprocessableEntity, reviewed, err.Error())
		return
	}
	jobID, err := s.recordAssisted(ctx, reviewed, candidates)
	if err != nil {
		s.notice(w, r, http.StatusInternalServerError, "The provider returned suggestions, but the Studio could not save them.")
		return
	}
	http.Redirect(w, r, jobURL(jobID), http.StatusSeeOther)
}

func (s *studio) recordAssisted(ctx context.Context, reviewed string, candidates []Candidate) (int64, error) {
	if len(candidates) < 1 || len(candidates) > 12 {
		return 0, fmt.Errorf("provider proposal count is invalid")
	}
	resolver := matcher{store: s.store, cache: make(map[string][]content.Record)}
	var proposals []change
	for _, candidate := range candidates {
		proposal, err := resolver.match(ctx, candidate, 0)
		if err != nil {
			return 0, err
		}
		proposal.Evidence = clip(reviewed, 240)
		proposals = append(proposals, proposal)
	}
	tx, err := s.store.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	now := time.Now().Unix()
	row, err := tx.ExecContext(ctx, "INSERT INTO import_jobs(mode,status,created,updated) VALUES('structured','review',?,?)", now, now)
	if err != nil {
		return 0, err
	}
	jobID, err := row.LastInsertId()
	if err != nil {
		return 0, err
	}
	row, err = tx.ExecContext(ctx, "INSERT INTO import_sources(job_id,name,extracted,created) VALUES(?,?,?,?)", jobID, "AI-assisted source", reviewed, now)
	if err != nil {
		return 0, err
	}
	sourceID, err := row.LastInsertId()
	if err != nil {
		return 0, err
	}
	for _, proposal := range proposals {
		if err := writeChange(ctx, tx, jobID, sourceID, proposal); err != nil {
			return 0, err
		}
	}
	if err := content.Audit(ctx, tx, "import.ai_review", strconv.FormatInt(jobID, 10)); err != nil {
		return 0, err
	}
	return jobID, tx.Commit()
}
