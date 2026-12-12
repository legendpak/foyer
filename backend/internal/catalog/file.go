package catalog

import (
	"bytes"
	"cmp"
	"encoding/xml"
	"errors"
	"fmt"
	"image/png"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// file is the YAML shape of the catalog.
type file struct {
	ServiceGroups map[string]struct{} `yaml:"serviceGroups"`
	TrustTiers    []trustTier         `yaml:"trustTiers"`
	Services      []fileService       `yaml:"services"`
}

type fileService struct {
	ID          string     `yaml:"id"`
	Name        string     `yaml:"name"`
	Description string     `yaml:"description"`
	Icon        string     `yaml:"icon"`
	URL         string     `yaml:"url"`
	Groups      []string   `yaml:"groups"`
	Links       []fileLink `yaml:"links"`
	Status      *struct {
		Check string `yaml:"check"`
	} `yaml:"status"`
}

type fileLink struct {
	Label string `yaml:"label"`
	URL   string `yaml:"url"`
}

var slug = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// build validates the file and reads the icons, whose paths are relative to dir.
func (f file) build(dir string) (*Catalog, error) {
	var p problems
	if len(f.ServiceGroups) == 0 {
		p.add("serviceGroups", "must declare at least one Service group")
	}
	if len(f.Services) == 0 {
		p.add("services", "must list at least one service")
	}
	for group := range f.ServiceGroups {
		if blank(group) {
			p.add("serviceGroups", "a group name is empty")
		}
	}
	f.checkTrustTiers(&p)

	services := make([]Service, 0, len(f.Services))
	seen := make(map[string]bool)
	for i, s := range f.Services {
		entry := fmt.Sprintf("services[%d]", i)
		if s.ID != "" {
			entry += fmt.Sprintf(" %q", s.ID)
		}
		switch {
		case !slug.MatchString(s.ID):
			p.add(entry, "id must be lowercase letters, digits and single hyphens")
		case seen[s.ID]:
			p.add(entry, "id is used by an earlier service")
		}
		seen[s.ID] = true
		services = append(services, f.service(s, entry, dir, &p))
	}
	if len(p) > 0 {
		return nil, errors.Join(p...)
	}
	return &Catalog{services: services, serviceGroups: f.ServiceGroups, trustTiers: f.TrustTiers}, nil
}

func (f file) checkTrustTiers(p *problems) {
	tiers, groups := make(map[string]bool), make(map[string]bool)
	for i, t := range f.TrustTiers {
		entry := fmt.Sprintf("trustTiers[%d]", i)
		if t.Tier != "" {
			entry += fmt.Sprintf(" %q", t.Tier)
		}
		switch {
		case blank(t.Tier):
			p.add(entry, "tier is missing")
		case tiers[t.Tier]:
			p.add(entry, "tier is used by an earlier entry")
		}
		_, isServiceGroup := f.ServiceGroups[t.Group]
		switch {
		case blank(t.Group):
			p.add(entry, "group is missing")
		case groups[t.Group]:
			p.add(entry, "group %q already grants an earlier tier", t.Group)
		case isServiceGroup:
			p.add(entry, "group %q is also in serviceGroups", t.Group)
		}
		tiers[t.Tier], groups[t.Group] = true, true
	}
}

func (f file) service(s fileService, entry, dir string, p *problems) Service {
	service := Service{ID: s.ID, Name: s.Name, Description: s.Description, URL: s.URL, Groups: s.Groups}
	if blank(s.Name) {
		p.add(entry, "name is missing")
	}
	if !isHTTPS(s.URL) {
		p.add(entry, "url must be an absolute https:// URL")
	}
	if len(s.Groups) == 0 {
		p.add(entry, "groups must list at least one Service group")
	}
	for _, group := range s.Groups {
		if _, declared := f.ServiceGroups[group]; !declared {
			p.add(entry, "groups: %q is not in serviceGroups", group)
		}
	}
	for i, link := range s.Links {
		if blank(link.Label) {
			p.add(entry, "links[%d]: label is missing", i)
		}
		if !isHTTPS(link.URL) && !isDocsPath(link.URL) {
			p.add(entry, "links[%d]: url must be an absolute https:// URL or a /docs/ path", i)
		}
		service.Links = append(service.Links, Link(link))
	}
	if s.Status != nil {
		if blank(s.Status.Check) {
			p.add(entry, "status: check is missing")
		}
		service.StatusCheck = s.Status.Check
	}
	icon, err := readIcon(dir, s.Icon)
	if err != nil {
		p.add(entry, "icon: %v", err)
	}
	service.Icon = icon
	return service
}

func blank(s string) bool {
	return strings.TrimSpace(s) == ""
}

func isHTTPS(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return false
	}
	_, err = strconv.ParseUint(cmp.Or(u.Port(), "443"), 10, 16)
	return err == nil
}

// isDocsPath reports whether raw is /docs/ or a path below it, and a browser
// can't resolve it to anything else.
func isDocsPath(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "" && u.Host == "" && u.User == nil &&
		strings.HasPrefix(u.Path, "/docs/") && path.Clean(u.Path) == strings.TrimSuffix(u.Path, "/") &&
		!strings.Contains(u.Path, `\`)
}

func readIcon(dir, name string) (Icon, error) {
	if name == "" {
		return Icon{}, errors.New("the path is missing")
	}
	if !filepath.IsLocal(name) {
		return Icon{}, fmt.Errorf("%q must be a path inside the catalog's directory", name)
	}
	var contentType string
	var check func([]byte) error
	switch strings.ToLower(filepath.Ext(name)) {
	case ".svg":
		contentType, check = "image/svg+xml", checkSVG
	case ".png":
		contentType, check = "image/png", checkPNG
	default:
		return Icon{}, fmt.Errorf("%q must be an .svg or .png file", name)
	}
	data, err := os.ReadFile(filepath.Join(dir, name)) //nolint:gosec // The deployer chooses the path.
	if pathError, ok := errors.AsType[*fs.PathError](err); ok {
		return Icon{}, fmt.Errorf("can't read %q: %w", name, pathError.Err)
	}
	if err != nil {
		return Icon{}, err
	}
	if err := check(data); err != nil {
		return Icon{}, fmt.Errorf("%q: %w", name, err)
	}
	return Icon{ContentType: contentType, Data: data}, nil
}

func checkPNG(data []byte) error {
	if _, err := png.DecodeConfig(bytes.NewReader(data)); err != nil {
		return fmt.Errorf("not a PNG image: %w", err)
	}
	return nil
}

// checkSVG checks that data starts an SVG document. The rest is left to the
// browser, because drawing tools write XML that Go's decoder doesn't accept.
func checkSVG(data []byte) error {
	decoder := xml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\ufeff"))))
	decoder.Strict = false
	decoder.CharsetReader = func(_ string, input io.Reader) (io.Reader, error) { return input, nil }
	for {
		token, err := decoder.Token()
		if err != nil {
			return fmt.Errorf("not an SVG image: %w", err)
		}
		switch t := token.(type) {
		case xml.CharData:
			if len(bytes.TrimSpace(t)) > 0 {
				return errors.New("not an SVG image: it starts with text")
			}
		case xml.StartElement:
			if t.Name.Local != "svg" || t.Name.Space == "" {
				return errors.New("not an SVG image: its root isn't an svg element with an xmlns")
			}
			return nil
		}
	}
}
