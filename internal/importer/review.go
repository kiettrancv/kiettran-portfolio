package importer

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	"kiettran.site/portfolio/internal/content"
)

type fieldEditor struct {
	Definition content.FieldDef
	Value      string
}
type editReview struct {
	ID, SourceID, Target int64
	Kind                 content.KindDef
	Candidate            Candidate
	Fields               []fieldEditor
	Targets              []content.Record
}
type difference struct{ Label, Before, After string }
type sourceView struct {
	source
	Preview string
}
type changeView struct {
	change
	SourceName  string
	Differences []difference
	Eligible    bool
}
type jobView struct {
	Job                    job
	CSRF                   string
	Sources                []sourceView
	Changes                []changeView
	Kinds                  []content.KindDef
	Editor                 *editReview
	Retry, HasEligible, AI bool
}

func (s *studio) review(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := idValue(r.PathValue("job"))
	j, err := s.job(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		s.notice(w, r, 404, "The import is unavailable.")
		return
	}
	if err != nil {
		s.notice(w, r, 500, "Could not read the import.")
		return
	}
	files, err := s.sources(ctx, id)
	if err != nil {
		s.notice(w, r, 500, "Could not read source details.")
		return
	}
	changes, err := readChanges(ctx, s.store.DB, id)
	if err != nil {
		s.notice(w, r, 500, "Could not read proposals.")
		return
	}
	view := jobView{Job: j, CSRF: s.csrf(r), Kinds: content.Kinds, AI: s.config.AI != nil}
	byID := make(map[int64]source, len(files))
	for _, f := range files {
		view.Sources = append(view.Sources, sourceView{source: f, Preview: clip(f.Text, 16000)})
		byID[f.ID] = f
		if f.Key != "" && j.Status != "processing" && (j.Status != "review" || f.Problem != "") {
			view.Retry = true
		}
	}
	for _, c := range changes {
		eligible := c.State == "new" || c.State == "update"
		view.HasEligible = view.HasEligible || eligible
		view.Changes = append(view.Changes, changeView{change: c, SourceName: byID[c.SourceID].Name, Differences: c.differences(), Eligible: eligible})
	}
	if j.Status == "review" {
		q := r.URL.Query()
		selected := editReview{ID: idValue(q.Get("change")), SourceID: idValue(q.Get("source"))}
		for _, c := range changes {
			if c.ID == selected.ID {
				selected.SourceID = c.SourceID
				selected.Target = c.Before.ID
				selected.Candidate = c.Candidate
				break
			}
		}
		if f, ok := byID[selected.SourceID]; ok && f.Problem == "" {
			key := selected.Candidate.Kind
			if q.Get("kind") != "" {
				key = q.Get("kind")
			}
			kind, ok := content.Kind(key)
			if !ok {
				kind, _ = content.Kind("projects")
			}
			selected.Kind = kind
			for _, d := range kind.Fields {
				selected.Fields = append(selected.Fields, fieldEditor{Definition: d, Value: selected.Candidate.Fields[d.Key]})
			}
			targets, err := s.store.Drafts(ctx, kind.Key)
			if err != nil {
				s.notice(w, r, 500, "Could not read possible draft targets.")
				return
			}
			for _, d := range targets {
				if d.Locale == "en" && !d.Archived {
					selected.Targets = append(selected.Targets, d)
				}
			}
			view.Editor = &selected
		}
	}
	s.page(w, r, 200, fmt.Sprintf("Review import %d", id), "review", view)
}

func (c change) differences() []difference {
	if c.After.Title == "" {
		return nil
	}
	var out []difference
	add := func(label, before, after string) {
		if before != after {
			out = append(out, difference{label, clip(before, 1800), clip(after, 1800)})
		}
	}
	add("Title", c.Before.Title, c.After.Title)
	add("Slug", c.Before.Slug, c.After.Slug)
	add("Summary", c.Before.Summary, c.After.Summary)
	add("Body", c.Before.Body, c.After.Body)
	if kind, ok := content.Kind(c.Candidate.Kind); ok {
		for _, d := range kind.Fields {
			add(d.Label, c.Before.Fields[d.Key], c.After.Fields[d.Key])
		}
	}
	return out
}
