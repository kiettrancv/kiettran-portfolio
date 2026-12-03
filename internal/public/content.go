package public

import (
	"context"
	"strconv"
	"strings"
	"time"

	"kiettran.site/portfolio/internal/content"
)

var projectSections = []detail{
	{"Problem statement", "problem_statement"}, {"Objectives", "objectives"}, {"Architecture", "architecture"},
	{"Implementation", "implementation"}, {"Technical decisions", "technical_decisions"}, {"Challenges", "challenges"},
	{"Troubleshooting", "troubleshooting"}, {"Security", "security"}, {"CI/CD workflow", "ci_cd"}, {"Monitoring", "monitoring"},
	{"Backup and recovery", "backup_recovery"}, {"Testing", "testing"}, {"Results", "results"},
	{"Lessons learned", "lessons_learned"}, {"Future improvements", "future_improvements"},
}

var relations = map[string][]detail{
	"projects":       {{"skill_ids", "skills"}},
	"experience":     {{"skill_ids", "skills"}, {"project_ids", "projects"}},
	"skills":         {{"project_ids", "projects"}, {"experience_ids", "experience"}, {"certification_ids", "certifications"}, {"category_id", "skill-categories"}},
	"certifications": {{"skill_ids", "skills"}},
}

func (s server) image(ctx context.Context, id string, preview bool, kind string) image {
	if !mediaID.MatchString(id) {
		return image{}
	}
	asset, err := s.media.Get(ctx, id, !preview)
	if err != nil || (kind == "pdf" && asset.MIME != "application/pdf") || (kind != "pdf" && !strings.HasPrefix(asset.MIME, "image/")) {
		return image{}
	}
	path := "/media/" + asset.ID
	if preview {
		path = "/admin/media/" + asset.ID + "/file"
	}
	return image{URL: path, Alt: asset.Alt, Caption: asset.Caption, Width: asset.Width, Height: asset.Height}
}

func (s server) references(ctx context.Context, kind string) (map[int64]content.Record, error) {
	index := make(map[int64]content.Record)
	for _, relation := range relations[kind] {
		records, err := s.store.PublicIndex(ctx, relation.Value)
		if err != nil {
			return nil, err
		}
		for _, record := range records {
			index[record.ID] = record
		}
	}
	return index, nil
}

func (s server) items(ctx context.Context, kind string) ([]item, error) {
	records, err := s.store.Public(ctx, kind)
	if err != nil || len(records) == 0 {
		return nil, err
	}
	if kind == "projects" {
		cards := make([]item, 0, len(records))
		for _, record := range records {
			cards = append(cards, s.projectCard(ctx, record, false))
		}
		return cards, nil
	}
	index, err := s.references(ctx, kind)
	if err != nil {
		return nil, err
	}
	out := make([]item, 0, len(records))
	for _, record := range records {
		out = append(out, s.item(ctx, record, false, index))
	}
	return out, nil
}

func (s server) projectCard(ctx context.Context, rec content.Record, preview bool) item {
	fields := rec.Fields
	return item{
		Record: rec,
		URL:    "/projects/" + rec.Slug,
		Tone:   designTone(fields["category"]),
		Date:   dateRange(fields),
		Media:  s.image(ctx, fields["cover_id"], preview, "image"),
		Links:  collectLinks(fields, "Source code", "github_url", "Live demo", "demo_url", "Documentation", "documentation_url"),
	}
}

func (s server) item(ctx context.Context, rec content.Record, preview bool, index map[int64]content.Record) item {
	entry := item{Record: rec}
	fields := rec.Fields
	switch rec.Kind {
	case "projects":
		entry = s.projectCard(ctx, rec, preview)
		entry.Diagram = s.image(ctx, fields["diagram_id"], preview, "image")
		for _, id := range split(fields["gallery_ids"]) {
			if img := s.image(ctx, id, preview, "image"); img.URL != "" {
				entry.Gallery = append(entry.Gallery, img)
			}
		}
		entry.Facts = collectDetails(fields, []detail{{"Category", "category"}, {"Status", "status"}, {"Experience type", "experience_type"}, {"Technologies", "technologies"}})
		if entry.Date != "" {
			entry.Facts = append(entry.Facts, detail{"Dates", entry.Date})
		}
		entry.Details = collectDetails(fields, projectSections)
	case "notes":
		entry.URL = "/notes/" + rec.Slug
		entry.Media = s.image(ctx, fields["cover_id"], preview, "image")
	case "experience":
		entry.URL = "/experience#" + rec.Slug
		entry.Facts = collectDetails(fields, []detail{{"Employer", "company"}, {"Employment type", "employment_type"}, {"Location", "location"}})
		if dates := dateRange(fields); dates != "" {
			entry.Facts = append(entry.Facts, detail{"Dates", dates})
		}
		entry.Details = collectDetails(fields, []detail{{"Achievements", "achievements"}})
	case "education":
		entry.URL = "/education#" + rec.Slug
		entry.Facts = collectDetails(fields, []detail{{"Degree", "degree"}, {"Major", "major"}, {"GPA", "gpa"}})
		if dates := dateRange(fields); dates != "" {
			entry.Facts = append(entry.Facts, detail{"Dates", dates})
		}
		entry.Details = collectDetails(fields, []detail{{"Scholarships", "scholarships"}, {"Coursework", "coursework"}, {"Academic projects", "academic_projects"}})
	case "certifications":
		entry.URL = "/certifications#" + rec.Slug
		entry.Media = s.image(ctx, fields["image_id"], preview, "image")
		entry.Links = collectLinks(fields, "View credential", "credential_url")
		entry.Facts = collectDetails(fields, []detail{{"Issued by", "issuer"}, {"Credential ID", "credential_id"}})
		if value := readableDate(fields["issue_date"]); value != "" {
			entry.Facts = append(entry.Facts, detail{"Issued", value})
		}
		if value := readableDate(fields["expiry_date"]); value != "" {
			entry.Facts = append(entry.Facts, detail{"Expires", value})
		}
	case "resume":
		entry.Media = s.image(ctx, fields["media_id"], preview, "pdf")
	case "profile":
		entry.Media = s.image(ctx, fields["image_id"], preview, "image")
	}
	for _, relation := range relations[rec.Kind] {
		for _, id := range split(fields[relation.Label]) {
			n, err := strconv.ParseInt(id, 10, 64)
			if err != nil {
				continue
			}
			if related, ok := index[n]; ok {
				if related.Kind == "skill-categories" {
					entry.Fields["category"] = related.Title
					continue
				}
				separator := "#"
				if related.Kind == "projects" {
					separator = "/"
				}
				entry.Related = append(entry.Related, link{related.Title, "/" + related.Kind + separator + related.Slug})
			}
		}
	}
	return entry
}

func collectDetails(fields map[string]string, options []detail) []detail {
	var values []detail
	for _, entry := range options {
		if value := fields[entry.Value]; value != "" {
			values = append(values, detail{entry.Label, value})
		}
	}
	return values
}

func designTone(category string) string {
	switch strings.ToLower(category) {
	case "devops", "automation", "containerization":
		return "pipeline"
	case "networking", "cloud", "homelab":
		return "network"
	default:
		return "hardware"
	}
}

func readableDate(value string) string {
	for i, layout := range []string{time.DateOnly, "2006-01", "2006"} {
		if when, err := time.Parse(layout, value); err == nil {
			return when.Format([]string{"Jan 2, 2006", "Jan 2006", "2006"}[i])
		}
	}
	return value
}

func dateRange(fields map[string]string) string {
	start, end := readableDate(fields["start_date"]), readableDate(fields["end_date"])
	switch {
	case start != "" && end != "":
		return start + " – " + end
	case start != "":
		return "From " + start
	default:
		return end
	}
}
