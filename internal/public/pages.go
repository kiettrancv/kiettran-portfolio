package public

import (
	"context"
	"html/template"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"kiettran.site/portfolio/internal/content"
)

type link struct {
	Label, URL string
}

type image struct {
	URL, Alt, Caption string
	Width, Height     int
}

type detail struct {
	Label, Value string
}

type item struct {
	content.Record
	URL, Tone, Date string
	Media           image
	Diagram         image
	Gallery         []image
	Facts           []detail
	Details         []detail
	Links           []link
	Related         []link
}

type group struct {
	Title string
	Items []item
}

type section struct {
	Key, Title, Description, Body, Layout string
	Primary, Secondary                    link
}

type pageData struct {
	AssetRoot, Title, Description, Canonical, SocialImage, Theme, Accent string
	Brand, Path, View, H1, Intro, Body, Filter, FooterNote, Copyright    string
	Year                                                                 int
	Preview, Notes                                                       bool
	Profile, Settings                                                    content.Record
	ProfileImage                                                         image
	Header, Footer, Social                                               []link
	Contacts                                                             []link
	Sections                                                             []section
	Projects, Experience, Education, Items                               []item
	SkillGroups                                                          []group
	Categories                                                           []string
	Item                                                                 item
	Resume                                                               item
}

func (s server) shell(ctx context.Context, path string) (pageData, error) {
	data := pageData{
		AssetRoot: assetRoot, Brand: "KietTran", Path: path, Year: time.Now().Year(),
		Canonical: s.baseURL + path, SocialImage: s.baseURL + assetRoot + "social.jpg",
	}
	profiles, err := s.store.Public(ctx, "profile")
	if err != nil {
		return data, err
	}
	if len(profiles) > 0 {
		data.Profile = profiles[0]
		data.Brand = data.Profile.Title
		data.ProfileImage = s.image(ctx, data.Profile.Fields["image_id"], false, "")
		data.Social = collectLinks(data.Profile.Fields, "GitHub", "github_url", "LinkedIn", "linkedin_url")
		data.Contacts = append(data.Contacts, data.Social...)
		if value := data.Profile.Fields["email"]; value != "" {
			data.Contacts = append([]link{{"Email", "mailto:" + value}}, data.Contacts...)
		}
		if value := data.Profile.Fields["phone"]; value != "" {
			data.Contacts = append(data.Contacts, link{"Phone", "tel:" + strings.ReplaceAll(value, " ", "")})
		}
	}
	settings, err := s.optional(ctx, "settings", "site")
	if err != nil {
		return data, err
	}
	data.Settings = settings
	data.Notes = settings.Fields["notes_enabled"] == "true"
	data.FooterNote, data.Copyright = settings.Fields["footer"], settings.Fields["copyright"]
	appearance, err := s.optional(ctx, "appearance", "site")
	if err != nil {
		return data, err
	}
	data.Theme, data.Accent = appearance.Fields["theme"], appearance.Fields["accent"]

	seo, err := s.optional(ctx, "seo", "site")
	if err != nil {
		return data, err
	}
	data.Title = first(seo.Fields["seo_title"], data.Brand+" | Infrastructure Portfolio")
	data.Description = first(seo.Fields["seo_description"], data.Profile.Summary, "Infrastructure engineering portfolio, projects, experience, and résumé.")
	if share := s.image(ctx, seo.Fields["social_image_id"], false, ""); share.URL != "" {
		data.SocialImage = s.baseURL + share.URL
	}
	nav, err := s.store.Public(ctx, "navigation")
	if err != nil {
		return data, err
	}
	if len(nav) == 0 {
		data.Header = []link{{"Home", "/"}, {"Projects", "/projects"}, {"Experience", "/experience"}, {"About", "/about"}, {"Skills", "/skills"}, {"Résumé", "/resume"}, {"Contact", "/contact"}}
		if data.Notes {
			data.Header = append(data.Header, link{"Notes", "/notes"})
		}
		data.Footer = []link{{"Projects", "/projects"}, {"Education", "/education"}, {"Certifications", "/certifications"}, {"Contact", "/contact"}}
	} else {
		for _, entry := range nav {
			target := entry.Fields["url"]
			if !entry.Enabled || target == "" || (!data.Notes && (target == "/notes" || strings.HasPrefix(target, "/notes/"))) {
				continue
			}
			placement := entry.Fields["location"]
			if placement != "footer" {
				data.Header = append(data.Header, link{entry.Title, target})
			}
			if placement == "footer" || placement == "both" {
				data.Footer = append(data.Footer, link{entry.Title, target})
			}
		}
	}
	return data, nil
}

type pageDefinition struct {
	Title, Description, View, Empty string
}

var pages = map[string]pageDefinition{
	"about":          {"About", "Background and approach.", "about", "Profile details will appear here once published."},
	"projects":       {"Projects", "Infrastructure and automation case studies.", "projects", "Published case studies will appear here."},
	"experience":     {"Experience", "Professional roles and the systems behind them.", "list", "Published roles will appear here."},
	"skills":         {"Skills", "Tools and practices, grouped by experience and evidence.", "skills", "Published skills will appear here."},
	"education":      {"Education", "Academic background and projects.", "list", "Published education will appear here."},
	"certifications": {"Certifications and training", "Credentials and completed training.", "list", "Published credentials and training will appear here."},
	"resume":         {"Résumé", "A concise overview of experience, technical skills and education.", "resume", "A downloadable résumé will appear when a version is published."},
	"contact":        {"Contact", "Contact information and professional links.", "contact", "Contact details are currently unavailable."},
	"notes":          {"Notes", "Writing on infrastructure and system administration.", "list", "Published notes will appear here."},
	"privacy":        {"Privacy", "How this portfolio handles information.", "privacy", ""},
}

func (s server) build(r *http.Request, data *pageData) (int, error) {
	ctx := r.Context()
	if data.Path == "/" {
		return http.StatusOK, s.home(ctx, data)
	}
	key, slug, hasSlug := strings.Cut(strings.TrimPrefix(data.Path, "/"), "/")
	def, ok := pages[key]
	if !ok || (key == "notes" && !data.Notes) || (hasSlug && (r.PathValue("slug") == "" || key != "notes" && key != "projects")) {
		data.View, data.Title, data.H1, data.Intro = "missing", "Page not found | "+data.Brand, "Page not found", "The page you’re looking for is unavailable."
		return http.StatusNotFound, nil
	}
	if hasSlug {
		rec, err := s.optional(ctx, key, slug)
		if err != nil {
			return http.StatusInternalServerError, err
		}
		if rec.ID == 0 {
			data.View, data.Title, data.H1, data.Intro = "missing", "Page not found | "+data.Brand, "Page not found", "The page you’re looking for is unavailable."
			return http.StatusNotFound, nil
		}
		data.H1, data.View = rec.Title, "article"
		data.Intro = rec.Summary
		data.Title = first(rec.Fields["seo_title"], rec.Title+" | "+data.Brand)
		data.Description = first(rec.Fields["seo_description"], rec.Summary, def.Description)
		references, err := s.references(ctx, rec.Kind)
		if err != nil {
			return http.StatusInternalServerError, err
		}
		data.Item = s.item(ctx, rec, false, references)
		if data.Item.Media.URL != "" {
			data.SocialImage = s.baseURL + data.Item.Media.URL
		}
		return http.StatusOK, nil
	}
	page, err := s.optional(ctx, "pages", key)
	if err != nil {
		return http.StatusInternalServerError, err
	}
	data.View, data.H1, data.Intro, data.Body, data.Filter = def.View, first(page.Title, def.Title), first(page.Summary, def.Description), page.Body, ""
	data.Title = first(page.Fields["seo_title"], data.H1+" | "+data.Brand)
	data.Description = first(page.Fields["seo_description"], data.Intro)
	data.Item.Summary = def.Empty
	switch data.View {
	case "list", "projects", "skills":
		if data.Items, err = s.items(ctx, key); err != nil {
			break
		}
		if data.View == "projects" {
			filterProjects(data, r.URL.Query().Get("category"))
		}
		if data.View == "skills" {
			data.SkillGroups = groupSkills(data.Items)
		}
	case "resume":
		data.Resume, err = s.resume(ctx)
		if err != nil {
			break
		}
		if data.Experience, err = s.items(ctx, "experience"); err != nil {
			break
		}
		if data.Education, err = s.items(ctx, "education"); err != nil {
			break
		}
		data.Items, err = s.items(ctx, "skills")
	}
	return http.StatusOK, err
}

func (s server) home(ctx context.Context, data *pageData) error {
	data.View = "home"
	data.H1 = first(data.Profile.Title, "Infrastructure portfolio")
	data.Intro = first(data.Profile.Summary, "Engineering projects, experience and professional information as they are published.")
	configured, err := s.store.Public(ctx, "sections")
	if err != nil {
		return err
	}
	data.Sections = homeSections(configured, data.Settings)
	for _, section := range data.Sections {
		switch section.Key {
		case "hero":
			if data.Resume, err = s.resume(ctx); err != nil {
				return err
			}
			if section.Secondary.URL == "/resume#download" || section.Secondary.URL == "/resume" {
				data.setHeroResume(section, data.Resume.Media.URL)
			}
		case "work":
			projects, err := s.items(ctx, "projects")
			if err != nil {
				return err
			}
			for _, cfg := range configured {
				if cfg.Slug == section.Key && cfg.Fields["project_ids"] != "" {
					for _, id := range split(cfg.Fields["project_ids"]) {
						for _, project := range projects {
							if strconv.FormatInt(project.ID, 10) == id {
								data.Projects = append(data.Projects, project)
							}
						}
					}
					projects = nil
					break
				}
			}
			for _, project := range projects {
				if project.Featured {
					data.Projects = append(data.Projects, project)
				}
			}
			data.Projects = data.Projects[:min(4, len(data.Projects))]
		case "experience":
			if data.Experience, err = s.items(ctx, "experience"); err != nil {
				return err
			}
			data.Experience = data.Experience[:min(2, len(data.Experience))]
		case "skills":
			if data.Items, err = s.items(ctx, "skills"); err != nil {
				return err
			}
			data.Items = data.Items[:min(8, len(data.Items))]
		}
	}
	return nil
}

func (data *pageData) setHeroResume(current section, resumeURL string) {
	for i := range data.Sections {
		if data.Sections[i].Key != current.Key {
			continue
		}
		if resumeURL != "" && current.Secondary.URL == "/resume#download" {
			data.Sections[i].Secondary.URL = resumeURL
		} else if resumeURL == "" {
			data.Sections[i].Secondary = link{"View résumé", "/resume"}
		}
	}
}

func homeSections(configured []content.Record, settings content.Record) []section {
	features := []section{
		{Key: "hero", Layout: "split", Primary: link{first(settings.Fields["hero_cta_label"], "Explore my work"), first(settings.Fields["hero_cta_url"], "/projects")}, Secondary: link{first(settings.Fields["resume_cta_label"], "Download résumé"), first(settings.Fields["resume_cta_url"], "/resume#download")}},
		{Key: "work", Title: "Selected work", Primary: link{"All projects", "/projects"}},
		{Key: "experience", Title: "Experience", Primary: link{"View experience", "/experience"}},
		{Key: "skills", Title: "Technical skills", Primary: link{"View skills", "/skills"}},
		{Key: "contact", Title: "Get in touch", Primary: link{"Contact", "/contact"}},
	}
	var result []section
	seen := map[string]bool{}
	for _, cfg := range configured {
		seen[cfg.Slug] = true
		if cfg.Archived || !cfg.Enabled {
			continue
		}
		for _, feature := range features {
			if feature.Key != cfg.Slug {
				continue
			}
			feature.Title, feature.Description, feature.Body = cfg.Title, cfg.Summary, cfg.Body
			feature.Layout = first(cfg.Fields["layout"], feature.Layout)
			feature.Primary = link{first(cfg.Fields["cta_label"], feature.Primary.Label), first(cfg.Fields["cta_url"], feature.Primary.URL)}
			feature.Secondary = link{first(cfg.Fields["secondary_cta_label"], feature.Secondary.Label), first(cfg.Fields["secondary_cta_url"], feature.Secondary.URL)}
			result = append(result, feature)
		}
	}
	for _, feature := range features {
		if !seen[feature.Key] {
			result = append(result, feature)
		}
	}
	return result
}

func filterProjects(data *pageData, filter string) {
	seen := map[string]bool{}
	for _, project := range data.Items {
		category := project.Fields["category"]
		if category != "" && !seen[category] {
			seen[category] = true
			data.Categories = append(data.Categories, category)
		}
	}
	slices.Sort(data.Categories)
	for _, category := range data.Categories {
		if strings.EqualFold(filter, category) {
			data.Filter = category
			data.Items = slices.DeleteFunc(data.Items, func(project item) bool { return !strings.EqualFold(project.Fields["category"], filter) })
			return
		}
	}
}

func groupSkills(items []item) []group {
	var groups []group
	index := map[string]int{}
	for _, skill := range items {
		category := first(skill.Fields["category"], "Other skills")
		if n, found := index[category]; found {
			groups[n].Items = append(groups[n].Items, skill)
		} else {
			index[category] = len(groups)
			groups = append(groups, group{category, []item{skill}})
		}
	}
	return groups
}

func first(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func split(value string) []string {
	var parts []string
	for _, part := range strings.Split(value, ",") {
		if part = strings.TrimSpace(part); part != "" {
			parts = append(parts, part)
		}
	}
	return parts
}

func collectLinks(fields map[string]string, options ...string) []link {
	var links []link
	for i := 0; i+1 < len(options); i += 2 {
		if value := fields[options[i+1]]; value != "" {
			links = append(links, link{options[i], value})
		}
	}
	return links
}

func contactURL(raw string) template.URL {
	target, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	switch target.Scheme {
	case "mailto", "tel":
		if target.Opaque != "" {
			return template.URL(raw)
		}
	case "https", "http":
		if target.Hostname() != "" && target.User == nil {
			return template.URL(raw)
		}
	}
	return ""
}

func (data pageData) HasCode() bool {
	hasCode := func(value string) bool {
		return strings.Contains(value, "```") || strings.Contains(value, "~~~")
	}
	hasItemCode := func(entry item) bool {
		if hasCode(entry.Body) {
			return true
		}
		for _, detail := range entry.Details {
			if hasCode(detail.Value) {
				return true
			}
		}
		return false
	}
	if hasCode(data.Body) || hasCode(data.Profile.Body) || hasItemCode(data.Item) || hasItemCode(data.Resume) {
		return true
	}
	for _, section := range data.Sections {
		if hasCode(section.Body) {
			return true
		}
	}
	for _, items := range [][]item{data.Items, data.Experience} {
		for _, entry := range items {
			if hasItemCode(entry) {
				return true
			}
		}
	}
	return false
}

func (data pageData) HasHero() bool {
	for _, section := range data.Sections {
		if section.Key == "hero" {
			return true
		}
	}
	return false
}

func (s server) resume(ctx context.Context) (item, error) {
	records, err := s.store.Public(ctx, "resume")
	if err != nil {
		return item{}, err
	}
	for _, rec := range records {
		if rec.Fields["current"] == "true" {
			return s.item(ctx, rec, false, nil), nil
		}
	}
	return item{}, nil
}
