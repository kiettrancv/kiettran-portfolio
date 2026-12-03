package content

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

func Seed(ctx context.Context, s *Store, demo bool) error {
	records := ownerSeed()
	if demo {
		records = exampleSeed()
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if demo {
		var existing int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM records").Scan(&existing); err != nil {
			return err
		}
		if existing != 0 {
			return fmt.Errorf("Demo seed requires a separate empty database.")
		}
	}
	inserted := map[string]Record{}
	for _, rec := range records {
		var id int64
		err := tx.QueryRowContext(ctx, "SELECT id FROM records WHERE kind=? AND slug=? AND locale='en'", rec.Kind, rec.Slug).Scan(&id)
		if err == nil {
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		rec, err = s.SaveTx(ctx, tx, rec)
		if err != nil {
			return fmt.Errorf("seed %s: %w", rec.Slug, err)
		}
		inserted[rec.Kind+"/"+rec.Slug] = rec
		if demo {
			if err := publishSnapshot(ctx, tx, rec); err != nil {
				return err
			}
		}
	}
	if demo {
		if err := Audit(ctx, tx, "seed.demo", "development"); err != nil {
			return err
		}
	} else if err := linkOwnerSeed(ctx, tx, s, inserted); err != nil {
		return err
	}
	return tx.Commit()
}

func linkOwnerSeed(ctx context.Context, tx *sql.Tx, s *Store, inserted map[string]Record) error {
	findIDs := func(kind string, slugs ...string) (string, error) {
		var ids []string
		for _, slug := range slugs {
			var id int64
			err := tx.QueryRowContext(ctx, "SELECT id FROM records WHERE kind=? AND slug=? AND locale='en'", kind, slug).Scan(&id)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return "", err
			}
			ids = append(ids, strconv.FormatInt(id, 10))
		}
		return strings.Join(ids, ", "), nil
	}
	for _, key := range []string{"experience/hanbiro", "projects/self-hosted-harbor-container-registry", "projects/gitlab-ci-cd-for-java-and-vue-applications",
		"projects/on-premise-infrastructure-lab", "projects/openstack-private-cloud-lab", "projects/windows-active-directory-lab",
		"projects/physical-server-deployment-and-raid-configuration"} {
		rec, ok := inserted[key]
		if !ok {
			continue
		}
		refs := map[string][]string{
			"experience/hanbiro":                                         {"linux", "dns", "mysql", "mariadb", "bash", "nginx", "hardware-raid"},
			"projects/self-hosted-harbor-container-registry":             {"harbor", "docker"},
			"projects/gitlab-ci-cd-for-java-and-vue-applications":        {"gitlab-ci-cd", "docker"},
			"projects/on-premise-infrastructure-lab":                     {"pfsense", "haproxy"},
			"projects/openstack-private-cloud-lab":                       {"openstack"},
			"projects/windows-active-directory-lab":                      {"active-directory"},
			"projects/physical-server-deployment-and-raid-configuration": {"hardware-raid"},
		}
		related, err := findIDs("skills", refs[key]...)
		if err != nil {
			return err
		}
		rec.Fields["skill_ids"] = related
		if _, err := s.SaveTx(ctx, tx, rec); err != nil {
			return err
		}
	}
	for _, rec := range inserted {
		if rec.Kind != "skills" {
			continue
		}
		category, err := findIDs("skill-categories", Slug(rec.Fields["category"]))
		if err != nil {
			return err
		}
		rec.Fields["category_id"] = category
		if _, err := s.SaveTx(ctx, tx, rec); err != nil {
			return err
		}
	}
	return nil
}

func ownerSeed() []Record {
	records := []Record{
		{Kind: "profile", Slug: "kiet-tran", Title: "Kiet Tran", Summary: "Linux System Engineer focused on infrastructure, automation, and reliable systems.", Body: "Trần Tuấn Kiệt is based in Ho Chi Minh City, Vietnam, and is developing toward DevOps and infrastructure engineering.", Enabled: true, Fields: map[string]string{"role": "Linux System Engineer", "location": "Ho Chi Minh City, Vietnam"}},
		{Kind: "experience", Slug: "hanbiro", Title: "Linux System Engineer", Summary: "Linux systems administration and infrastructure operations.", Body: "- Administered and troubleshot Linux servers, DNS and mail services.\n- Worked with MySQL, MariaDB, Nginx, Apache and PHP-FPM.\n- Handled backup and recovery, network troubleshooting and Bash automation.\n- Assembled and deployed Supermicro servers, configured hardware RAID and coordinated rack mounting and equipment handover with FPT Data Center technicians.", Enabled: true, Fields: map[string]string{"company": "Hanbiro", "start_date": "2025-04", "end_date": "2026-10"}},
		{Kind: "education", Slug: "information-technology", Title: "Bachelor’s degree in Information Technology", Enabled: true, Fields: map[string]string{"school": "Ho Chi Minh City Open University", "degree": "Bachelor’s degree", "major": "Information Technology", "end_date": "2025", "gpa": "3.22/4.0", "show_gpa": "false"}},
		{Kind: "certifications", Slug: "devops-for-fresher", Title: "DevOps for Fresher", Summary: "Completed training.", Enabled: true, Fields: map[string]string{"issue_date": "2026-11", "training": "true"}},
		{Kind: "settings", Slug: "site", Title: "Site settings", Enabled: true, Fields: map[string]string{"notes_enabled": "false", "hero_cta_label": "Explore My Work", "hero_cta_url": "/projects", "resume_cta_label": "Download Resume", "resume_cta_url": "/resume#download"}},
		{Kind: "appearance", Slug: "site", Title: "Site appearance", Enabled: true, Fields: map[string]string{"accent": "forest", "theme": "system"}},
		{Kind: "seo", Slug: "site", Title: "Site search and sharing", Enabled: true, Fields: map[string]string{"seo_title": "Kiet Tran | Linux System Engineer", "seo_description": "Linux system engineering, infrastructure projects, and professional experience."}},
	}
	for i, name := range []string{"Operating Systems", "Linux Administration", "Networking", "DNS and Mail Infrastructure", "Databases", "Containers", "CI/CD", "Automation", "Monitoring", "Cloud and Virtualization", "Physical Infrastructure", "Security"} {
		records = append(records, Record{Kind: "skill-categories", Slug: Slug(name), Title: name, Position: (i + 1) * 10, Enabled: true})
	}
	for i, item := range []struct{ name, category, scope string }{
		{"Linux", "Linux Administration", "Professional experience"},
		{"DNS", "DNS and Mail Infrastructure", "Professional experience"},
		{"MySQL", "Databases", "Professional experience"},
		{"MariaDB", "Databases", "Professional experience"},
		{"Bash", "Automation", "Professional experience"},
		{"Nginx", "Networking", "Professional experience"},
		{"Hardware RAID", "Physical Infrastructure", "Professional experience"},
		{"Docker", "Containers", "Hands-on project"},
		{"Docker Compose", "Containers", "Hands-on project"},
		{"GitLab CI/CD", "CI/CD", "Hands-on project"},
		{"Harbor", "Containers", "Hands-on project"},
		{"pfSense", "Networking", "Homelab"},
		{"HAProxy", "Networking", "Homelab"},
		{"OpenStack", "Cloud and Virtualization", "Homelab"},
		{"Active Directory", "Operating Systems", "Homelab"},
	} {
		records = append(records, Record{Kind: "skills", Slug: Slug(item.name), Title: item.name, Position: (i + 1) * 10, Enabled: true,
			Fields: map[string]string{"category": item.category, "context": item.scope}})
	}
	for i, item := range []struct{ title, category, scope, technology, summary string }{
		{"Self-hosted Harbor Container Registry", "Infrastructure", "Hands-on project", "Harbor, Docker", "Personal work with a self-hosted container registry."},
		{"GitLab CI/CD for Java and Vue Applications", "DevOps", "Hands-on project", "GitLab CI/CD, Docker, Java, Vue", "Personal work with Java and Vue containerization and GitLab CI/CD."},
		{"On-premise Infrastructure Lab", "Networking", "Homelab", "pfSense, HAProxy", "Laboratory work with pfSense and HAProxy."},
		{"Mail Server Infrastructure", "System Administration", "Hands-on project", "Linux, Mail infrastructure", "Personal mail server deployment work."},
		{"Linux Server Migration", "System Administration", "Hands-on project", "Linux", "Personal Linux server migration work."},
		{"Windows Active Directory Lab", "Homelab", "Homelab", "Windows Server, Active Directory", "Laboratory work with Windows Active Directory."},
		{"OpenStack Private Cloud Lab", "Cloud", "Homelab", "OpenStack", "Laboratory work with an OpenStack environment."},
		{"Physical Server Deployment and RAID Configuration", "Infrastructure", "Professional experience", "Supermicro, Hardware RAID", "Professional experience with hardware assembly, RAID configuration and rack deployment."},
	} {
		records = append(records, Record{Kind: "projects", Slug: Slug(item.title), Title: item.title, Summary: item.summary, Enabled: true, Position: (i + 1) * 10,
			Featured: i < 3, Fields: map[string]string{"category": item.category, "experience_type": item.scope, "technologies": item.technology}})
	}
	for i, item := range []struct{ label, path string }{{"Home", "/"}, {"Projects", "/projects"}, {"Experience", "/experience"}, {"About", "/about"}, {"Skills", "/skills"}, {"Résumé", "/resume"}, {"Contact", "/contact"}} {
		records = append(records, Record{Kind: "navigation", Slug: Slug(item.label), Title: item.label, Enabled: true, Position: (i + 1) * 10, Fields: map[string]string{"url": item.path, "location": "both"}})
	}
	for i, item := range []struct{ slug, title string }{{"hero", "Introduction"}, {"work", "Selected work"}, {"experience", "Experience"}, {"skills", "Technical skills"}, {"contact", "Contact"}} {
		records = append(records, Record{Kind: "sections", Slug: item.slug, Title: item.title, Enabled: true, Position: (i + 1) * 10})
	}
	return records
}

func exampleSeed() []Record {
	return []Record{
		{Kind: "profile", Slug: "sample-engineer", Title: "Alex Morgan", Summary: "I work on Linux infrastructure, automated delivery, and the systems that keep applications dependable.", Body: "This portfolio is a synthetic example for testing the public pages and content management workflow.", Enabled: true, Fields: map[string]string{"role": "Infrastructure Engineer", "location": "Ho Chi Minh City, Vietnam", "availability": "Example portfolio", "email": "alex@example.invalid", "show_email": "true"}},
		{Kind: "projects", Slug: "registry-lab", Title: "Self-hosted Container Registry", Summary: "An isolated lab for distributing container images and managing access to build artifacts.", Enabled: true, Featured: true, Position: 10, Fields: map[string]string{"category": "Infrastructure", "status": "Lab", "experience_type": "Homelab", "technologies": "Harbor, Docker, Nginx", "problem_statement": "Teams need a predictable location for build artifacts.", "architecture": "The example has one reverse proxy, one registry, and a private build runner.", "testing": "This fictional case study validates image discovery and access control."}},
		{Kind: "projects", Slug: "delivery-pipeline", Title: "Application Delivery Pipeline", Summary: "A repeatable path from source review to immutable container releases.", Enabled: true, Featured: true, Position: 20, Fields: map[string]string{"category": "DevOps", "status": "Lab", "experience_type": "Hands-on project", "technologies": "GitLab CI/CD, Docker, Linux", "ci_cd": "Validate. Build. Scan. Publish. Verify."}},
		{Kind: "projects", Slug: "network-lab", Title: "On-premise Network Lab", Summary: "A network lab documenting routing, service boundaries and recovery.", Enabled: true, Featured: true, Position: 30, Fields: map[string]string{"category": "Networking", "status": "Lab", "experience_type": "Homelab", "technologies": "pfSense, HAProxy, Linux"}},
		{Kind: "experience", Slug: "sample-company", Title: "Infrastructure Engineer", Summary: "Synthetic experience used to verify the timeline and résumé layouts.", Enabled: true, Fields: map[string]string{"company": "Example Systems", "start_date": "2025-04", "end_date": "2026-04"}},
		{Kind: "skills", Slug: "linux", Title: "Linux", Enabled: true, Fields: map[string]string{"category": "Operating Systems", "context": "Hands-on project"}},
		{Kind: "skills", Slug: "docker", Title: "Docker", Enabled: true, Fields: map[string]string{"category": "Containers", "context": "Homelab"}},
		{Kind: "education", Slug: "sample-education", Title: "Information Technology", Enabled: true, Fields: map[string]string{"school": "Example University", "end_date": "2025"}},
		{Kind: "settings", Slug: "site", Title: "Site settings", Enabled: true, Fields: map[string]string{"notes_enabled": "true"}},
	}
}
