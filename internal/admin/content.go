package admin

import (
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"kiettran.site/portfolio/internal/content"
	"kiettran.site/portfolio/internal/media"
)

type option struct {
	Value, Label string
	Selected     bool
}
type editorField struct {
	content.FieldDef
	Value   string
	Options []option
}

func (p *Panel) entries(w http.ResponseWriter, r *http.Request) {
	kind, ok := content.Kind(r.PathValue("kind"))
	if !ok {
		p.RenderMessage(w, r, http.StatusNotFound, "Page unavailable", "Choose a module in the navigation.")
		return
	}
	records, err := p.store.Drafts(r.Context(), kind.Key)
	if err != nil {
		p.failed(w, r, err)
		return
	}
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	filter := r.URL.Query().Get("state")
	sort := r.URL.Query().Get("sort")
	if filter == "" {
		filter = "active"
	}
	records = slices.DeleteFunc(records, func(rec content.Record) bool {
		match := strings.Contains(strings.ToLower(rec.Title+" "+rec.Summary+" "+rec.Slug), strings.ToLower(query))
		switch filter {
		case "archived":
			return !match || !rec.Archived
		case "published":
			return !match || rec.Archived || !rec.Published
		case "draft":
			return !match || rec.Archived || rec.PublishedVersion == rec.Version
		case "all":
			return !match
		default:
			return !match || rec.Archived
		}
	})
	switch sort {
	case "title":
		slices.SortStableFunc(records, func(a, b content.Record) int {
			return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
		})
	case "updated":
		slices.SortStableFunc(records, func(a, b content.Record) int { return b.Updated.Compare(a.Updated) })
	}
	p.render(w, r, http.StatusOK, kind.Label, "records", struct {
		Kind                content.KindDef
		Records             []content.Record
		Query, Filter, Sort string
		CSRF                string
		PublicationLimit    int
	}{kind, records, query, filter, sort, CSRF(r), content.MaxPublicationEntries})
}

func (p *Panel) bulk(w http.ResponseWriter, r *http.Request) {
	kind, ok := content.Kind(r.PathValue("kind"))
	if !ok {
		p.RenderMessage(w, r, http.StatusNotFound, "Content type unavailable", "Choose a module in the navigation.")
		return
	}
	var records []content.Publication
	for _, selection := range r.PostForm["selection"] {
		idRaw, verRaw, found := strings.Cut(selection, ":")
		id, errID := strconv.ParseInt(idRaw, 10, 64)
		version, errVer := strconv.ParseInt(verRaw, 10, 64)
		if !found || errID != nil || errVer != nil || id < 1 || version < 1 {
			p.RenderMessage(w, r, http.StatusBadRequest, "Invalid selection", "Reload the content list and select records again.")
			return
		}
		records = append(records, content.Publication{ID: id, Version: version})
	}
	action := r.PostForm.Get("action")
	if action != "publish" && action != "unpublish" {
		p.RenderMessage(w, r, http.StatusBadRequest, "Invalid action", "Choose Publish selected or Unpublish selected.")
		return
	}
	if err := p.store.SetPublications(r.Context(), kind.Key, records, action == "publish"); err != nil {
		p.RenderMessage(w, r, http.StatusConflict, "Bulk operation could not complete", err.Error())
		return
	}
	http.Redirect(w, r, "/admin/"+kind.Key, http.StatusSeeOther)
}

func (p *Panel) newRecord(w http.ResponseWriter, r *http.Request) {
	kind, ok := content.Kind(r.PathValue("kind"))
	if !ok {
		p.RenderMessage(w, r, http.StatusNotFound, "Content type unavailable", "Choose a module in the navigation.")
		return
	}
	p.editor(w, r, http.StatusOK, content.Record{Kind: kind.Key, Locale: "en", Enabled: true, Position: 10}, "")
}

func (p *Panel) edit(w http.ResponseWriter, r *http.Request) {
	rec, ok := p.requestRecord(w, r, true)
	if !ok {
		return
	}
	p.editor(w, r, http.StatusOK, rec, "")
}

func (p *Panel) requestRecord(w http.ResponseWriter, r *http.Request, checkKind bool) (content.Record, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		p.RenderMessage(w, r, http.StatusNotFound, "Record unavailable", "Open the record from its module.")
		return content.Record{}, false
	}
	rec, err := p.store.Draft(r.Context(), id)
	if errors.Is(err, content.ErrMissing) || err == nil && checkKind && rec.Kind != r.PathValue("kind") {
		p.RenderMessage(w, r, http.StatusNotFound, "Record unavailable", "Open the record from its module.")
		return content.Record{}, false
	}
	if err != nil {
		p.failed(w, r, err)
		return content.Record{}, false
	}
	return rec, true
}

func (p *Panel) editor(w http.ResponseWriter, r *http.Request, status int, rec content.Record, fault string) {
	kind, _ := content.Kind(rec.Kind)
	title := "New " + strings.ToLower(kind.Label)
	if rec.ID != 0 {
		title = rec.Title
	}
	var fields []editorField
	items := map[string][]content.Record{}
	var assets []media.Asset
	for _, field := range kind.Fields {
		val := rec.Fields[field.Key]
		entry := editorField{FieldDef: field, Value: val}
		var err error
		switch field.Type {
		case "bool":
			entry.Options = makeChoices(val, "true", "false")
		case "layout":
			entry.Options = makeChoices(val, "split", "stacked")
		case "theme":
			entry.Options = makeChoices(val, "system", "light", "dark")
		case "accent":
			entry.Options = makeChoices(val, "forest", "slate", "clay")
		case "placement":
			entry.Options = makeChoices(val, "header", "footer", "both")
		case "image", "images", "pdf":
			if assets == nil {
				assets, err = p.media.List(r.Context())
			}
			for _, a := range assets {
				if field.Type == "pdf" && a.MIME == "application/pdf" || field.Type != "pdf" && strings.HasPrefix(a.MIME, "image/") {
					entry.Options = append(entry.Options, option{a.ID, a.Title, selected(val, a.ID)})
				}
			}
		default:
			if _, ok := content.Kind(field.Type); ok {
				list, loaded := items[field.Type]
				if !loaded {
					list, err = p.store.Drafts(r.Context(), field.Type)
					items[field.Type] = list
				}
				for _, related := range list {
					id := strconv.FormatInt(related.ID, 10)
					if related.ID != rec.ID && (!related.Archived || selected(val, id)) {
						entry.Options = append(entry.Options, option{id, related.Title, selected(val, id)})
					}
				}
			}
		}
		if err != nil {
			p.failed(w, r, err)
			return
		}
		fields = append(fields, entry)
	}
	p.render(w, r, status, title, "editor", struct {
		Record      content.Record
		Kind        content.KindDef
		Fields      []editorField
		CSRF, Error string
		BodyPreview template.HTML
	}{
		rec, kind, fields, CSRF(r), fault, content.Markdown(rec.Body),
	})
}

func selected(list, value string) bool {
	for _, item := range strings.Split(list, ",") {
		if strings.TrimSpace(item) == value {
			return true
		}
	}
	return false
}

func makeChoices(value string, choices ...string) []option {
	var out []option
	for _, c := range choices {
		out = append(out, option{c, c, value == c})
	}
	return out
}

func parseFormRecord(r *http.Request, kind content.KindDef) (content.Record, error) {
	get := r.PostForm.Get
	id, _ := strconv.ParseInt(get("id"), 10, 64)
	version, _ := strconv.ParseInt(get("version"), 10, 64)
	pos, err := strconv.Atoi(get("position"))
	rec := content.Record{ID: id, Version: version, Kind: kind.Key, Title: get("title"), Slug: get("slug"), Locale: get("locale"),
		Summary: get("summary"), Body: get("body"), Position: pos, Featured: get("featured") == "1", Enabled: get("enabled") == "1", Fields: map[string]string{}}
	for _, field := range kind.Fields {
		rec.Fields[field.Key] = strings.Join(r.PostForm["field."+field.Key], ",")
	}
	if err != nil {
		return rec, fmt.Errorf("Display order must be a whole number.")
	}
	return rec, nil
}

func (p *Panel) save(w http.ResponseWriter, r *http.Request) {
	kind, ok := content.Kind(r.PathValue("kind"))
	if !ok {
		p.RenderMessage(w, r, http.StatusNotFound, "Content type unavailable", "Choose a module in the navigation.")
		return
	}
	rec, parseErr := parseFormRecord(r, kind)
	if rec.ID != 0 {
		before, err := p.store.Draft(r.Context(), rec.ID)
		if err != nil || before.Kind != rec.Kind {
			p.RenderMessage(w, r, http.StatusNotFound, "Record unavailable", "Open the record from its module.")
			return
		}
		if before.Archived {
			p.RenderMessage(w, r, http.StatusConflict, "Record archived", "Restore an earlier revision to edit this record.")
			return
		}
		rec.Published = before.Published
		rec.PublishedVersion = before.PublishedVersion
	}
	if parseErr != nil {
		p.editor(w, r, http.StatusUnprocessableEntity, rec, parseErr.Error())
		return
	}
	saved, err := p.store.Save(r.Context(), rec)
	if err != nil {
		status := http.StatusUnprocessableEntity
		if errors.Is(err, content.ErrConflict) {
			status = http.StatusConflict
		}
		p.editor(w, r, status, rec, err.Error())
		return
	}
	http.Redirect(w, r, editURL(saved), http.StatusSeeOther)
}

func editURL(rec content.Record) string {
	return "/admin/edit/" + rec.Kind + "/" + strconv.FormatInt(rec.ID, 10)
}

func (p *Panel) action(w http.ResponseWriter, r *http.Request) {
	rec, ok := p.requestRecord(w, r, true)
	if !ok {
		return
	}
	version, _ := strconv.ParseInt(r.PostForm.Get("version"), 10, 64)
	var err error
	switch r.PostForm.Get("action") {
	case "publish":
		err = p.store.SetPublication(r.Context(), rec.ID, version, true)
	case "unpublish":
		err = p.store.SetPublication(r.Context(), rec.ID, version, false)
	case "archive":
		if r.PostForm.Get("confirm") != "yes" {
			p.RenderMessage(w, r, http.StatusBadRequest, "Confirmation required", "Select the archive confirmation and resubmit.")
			return
		}
		err = p.store.Archive(r.Context(), rec.ID, version)
		if err == nil {
			http.Redirect(w, r, "/admin/"+rec.Kind, http.StatusSeeOther)
			return
		}
	case "duplicate":
		if rec.Version != version {
			err = content.ErrConflict
		} else {
			rec, err = p.store.Duplicate(r.Context(), rec.ID)
		}
	default:
		p.RenderMessage(w, r, http.StatusBadRequest, "Unknown operation", "Choose a content action from the editor.")
		return
	}
	if err != nil {
		p.editor(w, r, http.StatusConflict, rec, err.Error())
		return
	}
	http.Redirect(w, r, editURL(rec), http.StatusSeeOther)
}

func (p *Panel) previewRecord(w http.ResponseWriter, r *http.Request) {
	rec, ok := p.requestRecord(w, r, false)
	if !ok {
		return
	}
	p.preview(w, r, rec)
}

func (p *Panel) markdown(w http.ResponseWriter, r *http.Request) {
	if len(r.PostForm.Get("body")) > 96000 {
		http.Error(w, "Markdown exceeds the field limit.", http.StatusUnprocessableEntity)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(content.Markdown(r.PostForm.Get("body"))))
}

func (p *Panel) revisions(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.URL.Query().Get("record"), 10, 64)
	versions, err := p.store.Revisions(r.Context(), id)
	if err != nil {
		p.failed(w, r, err)
		return
	}
	p.render(w, r, http.StatusOK, "Revisions", "revisions", versions)
}

func (p *Panel) previewRevision(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	rec, err := p.store.Revision(r.Context(), id)
	if err != nil {
		p.RenderMessage(w, r, http.StatusNotFound, "Revision unavailable", "Choose a revision from the history.")
		return
	}
	current, err := p.store.Draft(r.Context(), rec.ID)
	if err != nil {
		p.failed(w, r, err)
		return
	}
	p.render(w, r, http.StatusOK, "Revision", "revision", struct {
		ID              int64
		Current, Record content.Record
		Body            template.HTML
		CSRF            string
	}{id, current, rec, content.Markdown(rec.Body), CSRF(r)})
}

func (p *Panel) restore(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	version, _ := strconv.ParseInt(r.PostForm.Get("version"), 10, 64)
	rec, err := p.store.Restore(r.Context(), id, version)
	if err != nil {
		p.RenderMessage(w, r, http.StatusConflict, "Restore could not complete", err.Error())
		return
	}
	http.Redirect(w, r, editURL(rec), http.StatusSeeOther)
}

func (p *Panel) mediaList(w http.ResponseWriter, r *http.Request) {
	assets, err := p.media.List(r.Context())
	if err != nil {
		p.failed(w, r, err)
		return
	}
	query := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	filter := r.URL.Query().Get("type")
	assets = slices.DeleteFunc(assets, func(a media.Asset) bool {
		return !strings.Contains(strings.ToLower(a.Title+" "+a.Alt+" "+a.Caption), query) ||
			filter == "pdf" && a.MIME != "application/pdf" || filter == "image" && !strings.HasPrefix(a.MIME, "image/")
	})
	p.render(w, r, http.StatusOK, "Media", "media", struct {
		Assets                     []media.Asset
		Query, Filter, CSRF, Error string
	}{assets, query, filter, CSRF(r), ""})
}

func (p *Panel) mediaUpload(w http.ResponseWriter, r *http.Request) {
	in, header, err := r.FormFile("file")
	if err != nil {
		p.RenderMessage(w, r, http.StatusBadRequest, "File required", "Choose a PNG, JPEG, WebP or PDF.")
		return
	}
	defer in.Close()
	title := r.PostForm.Get("title")
	if strings.TrimSpace(title) == "" {
		pieces := strings.FieldsFunc(header.Filename, func(r rune) bool { return r == '/' || r == '\\' })
		if len(pieces) > 0 {
			title = pieces[len(pieces)-1]
		}
	}
	if _, err := p.media.Upload(r.Context(), title, in); err != nil {
		p.RenderMessage(w, r, http.StatusUnprocessableEntity, "Upload failed", err.Error())
		return
	}
	http.Redirect(w, r, "/admin/media", http.StatusSeeOther)
}

func (p *Panel) mediaUpdate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var err error
	if r.PostForm.Get("action") == "delete" {
		if r.PostForm.Get("confirm") != "yes" {
			p.RenderMessage(w, r, http.StatusBadRequest, "Confirmation required", "Select the file deletion confirmation and resubmit.")
			return
		}
		err = p.media.Delete(r.Context(), id)
	} else {
		err = p.media.Update(r.Context(), id, r.PostForm.Get("title"), r.PostForm.Get("alt"), r.PostForm.Get("caption"), r.PostForm.Get("public") == "1")
	}
	if err != nil {
		p.RenderMessage(w, r, http.StatusConflict, "File update failed", err.Error())
		return
	}
	http.Redirect(w, r, "/admin/media", http.StatusSeeOther)
}

type event struct {
	Action, Target string
	Created        time.Time
}

func (p *Panel) security(w http.ResponseWriter, r *http.Request) {
	events, err := p.events(r)
	if err != nil {
		p.failed(w, r, err)
		return
	}
	p.render(w, r, http.StatusOK, "Security", "security", struct {
		Events []event
		CSRF   string
	}{events, CSRF(r)})
}

func (p *Panel) events(r *http.Request) ([]event, error) {
	rows, err := p.store.DB.QueryContext(r.Context(), "SELECT action,target,created FROM audit_logs ORDER BY id DESC LIMIT 25")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []event
	for rows.Next() {
		var e event
		var epoch int64
		if err := rows.Scan(&e.Action, &e.Target, &epoch); err != nil {
			return nil, err
		}
		e.Created = time.Unix(epoch, 0).UTC()
		out = append(out, e)
	}
	return out, rows.Err()
}

func (p *Panel) dashboard(w http.ResponseWriter, r *http.Request) {
	type recent struct {
		Title, Kind, URL string
		Updated          time.Time
	}
	type recentImport struct {
		ID           int64
		Mode, Status string
		Updated      time.Time
	}
	data := struct {
		Published, Drafts, Skills, Certifications, Imports, Backups int
		Recent                                                      []recent
		Events                                                      []event
		RecentImports                                               []recentImport
	}{}
	err := p.store.DB.QueryRowContext(r.Context(), `SELECT
		(SELECT count(*) FROM published_snapshots WHERE kind='projects'),
		(SELECT count(*) FROM records d WHERE d.kind='projects' AND archived=0 AND NOT EXISTS
			(SELECT 1 FROM published_snapshots p WHERE p.record_id=d.id AND p.version=d.version)),
		(SELECT count(*) FROM records WHERE kind='skills' AND archived=0),
		(SELECT count(*) FROM records WHERE kind='certifications' AND archived=0)`).Scan(&data.Published, &data.Drafts, &data.Skills, &data.Certifications)
	if err != nil {
		p.failed(w, r, err)
		return
	}
	if err := p.store.DB.QueryRowContext(r.Context(), "SELECT count(*) FROM import_jobs").Scan(&data.Imports); err != nil {
		p.log.Warn("import counter unavailable")
	}
	rows, err := p.store.DB.QueryContext(r.Context(), "SELECT title,kind,id,updated FROM records WHERE archived=0 ORDER BY updated DESC,id DESC LIMIT 6")
	if err != nil {
		p.failed(w, r, err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var item recent
		var id, epoch int64
		if err := rows.Scan(&item.Title, &item.Kind, &id, &epoch); err != nil {
			p.failed(w, r, err)
			return
		}
		item.Updated = time.Unix(epoch, 0).UTC()
		item.URL = "/admin/edit/" + url.PathEscape(item.Kind) + "/" + strconv.FormatInt(id, 10)
		data.Recent = append(data.Recent, item)
	}
	if err := rows.Err(); err != nil {
		p.failed(w, r, err)
		return
	}
	rows.Close()
	jobs, err := p.store.DB.QueryContext(r.Context(), "SELECT id,mode,status,updated FROM import_jobs ORDER BY updated DESC,id DESC LIMIT 5")
	if err != nil {
		p.failed(w, r, err)
		return
	}
	defer jobs.Close()
	for jobs.Next() {
		var j recentImport
		var at int64
		if err := jobs.Scan(&j.ID, &j.Mode, &j.Status, &at); err != nil {
			p.failed(w, r, err)
			return
		}
		j.Updated = time.Unix(at, 0).UTC()
		data.RecentImports = append(data.RecentImports, j)
	}
	if err := jobs.Err(); err != nil {
		p.failed(w, r, err)
		return
	}
	jobs.Close()
	data.Events, err = p.events(r)
	if err != nil {
		p.failed(w, r, err)
		return
	}
	data.Backups = len(p.backupFiles())
	p.render(w, r, http.StatusOK, "Dashboard", "dashboard", data)
}
