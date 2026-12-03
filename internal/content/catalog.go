package content

import (
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

type FieldDef struct {
	Key, Label, Type string
	Choices          []string
}

type KindDef struct {
	Key, Label string
	Fields     []FieldDef
}

func fields(spec string) []FieldDef {
	var out []FieldDef
	for _, item := range strings.Split(spec, " ") {
		if item == "" {
			continue
		}
		key, typ, _ := strings.Cut(item, ":")
		if typ == "" {
			typ = "text"
		}
		parts := strings.Split(key, "_")
		parts[0] = strings.ToUpper(parts[0][:1]) + parts[0][1:]
		label := strings.Join(parts, " ")
		for _, a := range []string{"url", "id", "seo", "cta", "gpa", "ci cd"} {
			label = strings.ReplaceAll(label, " "+a, " "+strings.ToUpper(a))
		}
		out = append(out, FieldDef{Key: key, Label: label, Type: typ})
	}
	return out
}

var Kinds = []KindDef{
	{"profile", "Profile", fields("role location availability email:email show_email:bool github_url:url linkedin_url:url phone show_phone:bool image_id:image")},
	{"experience", "Experience", fields("company employment_type location start_date:date end_date:date achievements:markdown skill_ids:skills project_ids:projects")},
	{"education", "Education", fields("school degree major start_date:date end_date:date gpa show_gpa:bool scholarships:markdown coursework:markdown academic_projects:markdown hide_school:bool hide_degree:bool hide_major:bool hide_start_date:bool hide_end_date:bool hide_dates:bool hide_scholarships:bool hide_coursework:bool hide_academic_projects:bool")},
	{"skills", "Skills", fields("category category_id:skill-categories context project_ids:projects experience_ids:experience certification_ids:certifications")},
	{"skill-categories", "Skill categories", nil},
	{"projects", "Projects", fields("subtitle category status experience_type start_date:date end_date:date technologies cover_id:image gallery_ids:images diagram_id:image github_url:url demo_url:url documentation_url:url seo_title seo_description skill_ids:skills problem_statement:markdown objectives:markdown architecture:markdown implementation:markdown technical_decisions:markdown challenges:markdown troubleshooting:markdown security:markdown ci_cd:markdown monitoring:markdown backup_recovery:markdown testing:markdown results:markdown lessons_learned:markdown future_improvements:markdown")},
	{"certifications", "Certifications and training", fields("issuer issue_date:date expiry_date:date credential_id credential_url:url image_id:image training:bool skill_ids:skills")},
	{"resume", "Résumé versions", fields("media_id:pdf current:bool locale_label")},
	{"notes", "Notes", fields("category seo_title seo_description cover_id:image")},
	{"pages", "Pages", fields("seo_title seo_description")},
	{"sections", "Homepage sections", fields("layout:layout cta_label cta_url:link secondary_cta_label secondary_cta_url:link project_ids:projects")},
	{"navigation", "Navigation", fields("url:link location:placement")},
	{"appearance", "Appearance", fields("accent:accent theme:theme")},
	{"seo", "Search and sharing", fields("seo_title seo_description social_image_id:image")},
	{"settings", "Site settings", fields("notes_enabled:bool footer copyright hero_cta_label hero_cta_url:link resume_cta_label resume_cta_url:link")},
}

func Kind(key string) (KindDef, bool) {
	for _, k := range Kinds {
		if key == k.Key {
			return k, true
		}
	}
	return KindDef{}, false
}

var (
	slugPattern   = regexp.MustCompile("^[a-z0-9]+(-[a-z0-9]+)*$")
	localePattern = regexp.MustCompile("^[a-z]{2,3}(-[A-Z]{2})?$")
	mediaPattern  = regexp.MustCompile("^[0-9a-f]{32}$")
	phonePattern  = regexp.MustCompile("^[+0-9 ()-]{4,30}$")
	ErrConflict   = errors.New("This record changed after you opened it. Reload the record and review your edits.")
	ErrMissing    = errors.New("Record unavailable.")
)

func Slug(s string) string {
	var out strings.Builder
	separator := false
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		if r == 'đ' {
			r = 'd'
		}
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			if separator && out.Len() > 0 {
				out.WriteByte('-')
			}
			out.WriteRune(r)
			separator = false
		} else {
			separator = true
		}
	}
	return strings.TrimRight(out.String()[:min(out.Len(), 88)], "-")
}

func uniqueCSV(value string) []string {
	var values []string
	seen := map[string]bool{}
	for _, item := range strings.Split(value, ",") {
		item = strings.TrimSpace(item)
		key := strings.ToLower(strings.Join(strings.Fields(item), " "))
		if key != "" && !seen[key] {
			seen[key] = true
			values = append(values, item)
		}
	}
	return values
}

func Normalize(r *Record) error {
	k, ok := Kind(r.Kind)
	if !ok {
		return fmt.Errorf("Choose a supported content type.")
	}
	r.Title = strings.TrimSpace(r.Title)
	r.Summary = strings.TrimSpace(r.Summary)
	r.Body = strings.TrimSpace(r.Body)
	r.Slug = Slug(r.Slug)
	if r.Slug == "" {
		r.Slug = Slug(r.Title)
	}
	if r.Locale == "" {
		r.Locale = "en"
	}
	if !localePattern.MatchString(r.Locale) || !slugPattern.MatchString(r.Slug) || r.Title == "" ||
		utf8.RuneCountInString(r.Title) > 160 || len(r.Summary) > 2400 || len(r.Body) > 96000 ||
		r.Position < 0 || r.Position > 100000 {
		return fmt.Errorf("Enter a title (up to 160 characters), a valid slug and language, and content within the field limits.")
	}
	clean := make(map[string]string)
	total := len(r.Body) + len(r.Summary)
	for _, f := range k.Fields {
		v := strings.TrimSpace(r.Fields[f.Key])
		if v == "" {
			continue
		}
		if err := validateField(f, v); err != nil {
			return err
		}
		total += len(v)
		if total > 128000 {
			return fmt.Errorf("This record exceeds the combined content limit of 128,000 bytes.")
		}
		if f.Key == "technologies" || f.Type == "images" || isRelationship(f.Type) {
			v = strings.Join(uniqueCSV(v), ", ")
		}
		clean[f.Key] = v
	}
	r.Fields = clean
	return nil
}

func isRelationship(typ string) bool {
	switch typ {
	case "skills", "skill-categories", "projects", "experience", "certifications":
		return true
	}
	return false
}

func validateField(f FieldDef, v string) error {
	valid := len(v) <= 1800
	switch f.Type {
	case "markdown":
		valid = len(v) <= 32000
	case "url", "link":
		u, err := url.Parse(v)
		valid = err == nil && u.User == nil && ((u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "")
		if f.Type == "link" && strings.HasPrefix(v, "/") && !strings.HasPrefix(v, "//") && !strings.ContainsAny(v, "\\\r\n") && err == nil && u.Host == "" {
			valid = true
		}
	case "email":
		addr, err := mail.ParseAddress(v)
		valid = err == nil && addr.Address == v && addr.Name == "" && len(v) <= 254
	case "date":
		valid = false
		for _, layout := range []string{"2006-01-02", "2006-01", "2006"} {
			if _, err := time.Parse(layout, v); err == nil {
				valid = true
			}
		}
	case "bool":
		valid = v == "true" || v == "false"
	case "image", "pdf", "images":
		list := uniqueCSV(v)
		valid = len(list) > 0 && len(list) <= 12 && (f.Type == "images" || len(list) == 1 && v == list[0])
		for _, id := range list {
			valid = valid && mediaPattern.MatchString(id)
		}
	case "placement":
		valid = v == "header" || v == "footer" || v == "both"
	case "layout":
		valid = v == "stacked" || v == "split"
	case "accent":
		valid = v == "forest" || v == "slate" || v == "clay"
	case "theme":
		valid = v == "system" || v == "light" || v == "dark"
	}
	if f.Key == "phone" {
		valid = phonePattern.MatchString(v)
	}
	if isRelationship(f.Type) {
		values := uniqueCSV(v)
		valid = len(values) > 0 && len(values) <= 30 && (f.Type != "skill-categories" || len(values) == 1)
		for _, id := range values {
			n, err := strconv.ParseInt(id, 10, 64)
			valid = valid && err == nil && n > 0
		}
	}
	if !valid {
		return fmt.Errorf("%s has an invalid value.", f.Label)
	}
	return nil
}
