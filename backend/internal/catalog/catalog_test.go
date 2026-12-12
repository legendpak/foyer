package catalog_test

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/legendpak/foyer/backend/internal/catalog"
)

const (
	svg = `<svg xmlns="http://www.w3.org/2000/svg"/>`
	// Drawing tools write files like this one.
	exportedSVG = "\ufeff" + `<?xml version="1.0" encoding="ISO-8859-1"?>
<!DOCTYPE svg PUBLIC "-//W3C//DTD SVG 1.1//EN" "http://www.w3.org/Graphics/SVG/1.1/DTD/svg11.dtd" [
	<!ENTITY ns_svg "http://www.w3.org/2000/svg">
]>
<!-- exported -->
<svg xmlns="&ns_svg;"><text>&copy;</text></svg>`
)

// valid is the smallest catalog that uses every field. Tests replace parts of it.
const valid = `serviceGroups:
  media: {}
  photos: {}
trustTiers:
  - {tier: basic, group: foyer-tier-basic}
  - {tier: trusted, group: foyer-tier-trusted}
services:
  - id: media
    name: Media server
    description: Films and TV
    icon: icons/media.svg
    url: https://media.example.test
    groups: [media]
    links: [{label: Guide, url: /docs/media-tv}]
    status: {check: media-check}
  - id: photos
    name: Photos
    icon: icons/photos.png
    url: https://photos.example.test/app
    groups: [photos, media]
`

// write puts a catalog and its icons in a directory and returns its path.
func write(t *testing.T, yaml string) string {
	t.Helper()
	var pixel bytes.Buffer
	if err := png.Encode(&pixel, image.NewGray(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "icons"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"catalog.yaml":     yaml,
		"icons/media.svg":  svg,
		"icons/photos.png": pixel.String(),
		"icons/page.svg":   "<html/>",
		"icons/tool.svg":   exportedSVG,
		"icons/cut.svg":    `<svg xmlns="http://www.w3.org/2000/svg" wid`,
		"icons/text.svg":   "text" + svg,
		"icons/bare.svg":   "<svg/>",
		"icons/empty.svg":  "",
		"icons/fake.png":   svg,
		"icons/media.gif":  "GIF89a",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(dir, "catalog.yaml")
}

func load(t *testing.T, path string) *catalog.Catalog {
	t.Helper()
	c, err := catalog.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func ids(services []catalog.Service) []string {
	var ids []string
	for _, s := range services {
		ids = append(ids, s.ID)
	}
	return ids
}

func TestLoadReadsEveryField(t *testing.T) {
	t.Parallel()
	services := load(t, write(t, valid)).Services()
	if got := ids(services); !slices.Equal(got, []string{"media", "photos"}) {
		t.Fatalf("services = %q, want file order", got)
	}
	media := services[0]
	if media.Name != "Media server" || media.Description != "Films and TV" ||
		media.URL != "https://media.example.test" || media.StatusCheck != "media-check" {
		t.Errorf("media = %+v", media)
	}
	if !slices.Equal(media.Links, []catalog.Link{{Label: "Guide", URL: "/docs/media-tv"}}) {
		t.Errorf("links = %+v", media.Links)
	}
	if media.Icon.ContentType != "image/svg+xml" || string(media.Icon.Data) != svg {
		t.Errorf("icon = %s %q", media.Icon.ContentType, media.Icon.Data)
	}
	if photos := services[1]; photos.Icon.ContentType != "image/png" || photos.StatusCheck != "" {
		t.Errorf("photos = %+v", photos)
	}
}

func TestMapGroups(t *testing.T) {
	t.Parallel()
	// The first case is the worked example the mapping was specified with.
	example := load(t, "../../../examples/catalog.yaml")
	tests := []struct {
		name                 string
		claim, groups, tiers []string
	}{
		{"groups, tiers and an unmapped group", []string{"media", "foyer-tier-basic", "admin"}, []string{"media"}, []string{"basic"}},
		{"tiers in catalog order", []string{"foyer-tier-trusted", "foyer-tier-basic"}, nil, []string{"basic", "trusted"}},
		{"tier name is not a group", []string{"basic"}, nil, nil},
		{"names match exactly", []string{"Media", "media ", "foyer-tier-Basic"}, nil, nil},
		{"repeated groups count once", []string{"photos", "media", "photos"}, []string{"photos", "media"}, nil},
		{"no groups", nil, nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			groups, tiers := example.MapGroups(tt.claim)
			if !slices.Equal(groups, tt.groups) || !slices.Equal(tiers, tt.tiers) {
				t.Errorf("MapGroups(%q) = %q, %q, want %q, %q", tt.claim, groups, tiers, tt.groups, tt.tiers)
			}
		})
	}
}

func TestVisibleTo(t *testing.T) {
	t.Parallel()
	c := load(t, write(t, valid))
	tests := []struct {
		name   string
		groups []string
		want   []string
	}{
		{"any listed group is enough, in catalog order", []string{"media"}, []string{"media", "photos"}},
		{"only the services of the group", []string{"photos"}, []string{"photos"}},
		{"several groups show a service once", []string{"photos", "media"}, []string{"media", "photos"}},
		{"no group sees nothing", nil, nil},
		{"unknown group sees nothing", []string{"admin"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := ids(c.VisibleTo(tt.groups)); !slices.Equal(got, tt.want) {
				t.Errorf("VisibleTo(%q) = %q, want %q", tt.groups, got, tt.want)
			}
		})
	}
}

func TestLoadRefuses(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		old, new string // replaced once in valid
		want     string // in the error, naming the entry
	}{
		{"unknown top-level field", "serviceGroups:", "sections: []\nserviceGroups:", "sections"},
		{"unknown service field", "    name: Photos", "    nmae: Photos", "nmae"},
		{"unknown link field", "label: Guide", "lable: Guide", "lable"},
		{"setting on a group", "media: {}", "media: {public: true}", "public"},
		{"repeated key", "    name: Photos", "    name: Photos\n    name: Pictures", "name"},
		{"second document", "serviceGroups:", "---\nservices: []\n---\nserviceGroups:", "one YAML document"},
		{"not YAML", "serviceGroups:", "\t{", "yaml"},

		{"missing id", "  - id: photos\n    name: Photos", "  - name: Photos", `services[1]: id`},
		{"id is not a slug", "id: photos", "id: My Photos", `services[1] "My Photos": id`},
		{"duplicate id", "id: photos", "id: media", `services[1] "media": id`},
		{"missing name", "    name: Photos\n", "", `"photos": name`},
		{"blank name", "name: Photos", `name: " "`, `"photos": name`},

		{"missing url", "    url: https://photos.example.test/app\n", "", `"photos": url`},
		{"http url", "https://photos", "http://photos", `"photos": url`},
		{"url without a host", "https://photos.example.test/app", "https:///app", `"photos": url`},
		{"url with an impossible port", "photos.example.test/app", "photos.example.test:99999/app", `"photos": url`},
		{"relative url", "https://photos.example.test/app", "/docs/photos", `"photos": url`},
		{"script url", "https://photos.example.test/app", "javascript:alert(1)", `"photos": url`},
		{"credentials in url", "https://photos", "https://user:pass@photos", `"photos": url`},

		{"missing link label", "label: Guide, ", "", `"media": links[0]: label`},
		{"http link", "/docs/media-tv", "http://docs.example.test", `"media": links[0]: url`},
		{"link outside the docs", "/docs/media-tv", "/auth/logout", `"media": links[0]: url`},
		{"link climbing out of the docs", "/docs/media-tv", "/docs/../auth/logout", `"media": links[0]: url`},
		{"encoded climb out of the docs", "/docs/media-tv", "/docs/%2e%2e/auth/logout", `"media": links[0]: url`},
		{"backslash climb out of the docs", "/docs/media-tv", `/docs/..\auth`, `"media": links[0]: url`},
		{"link to another host", "/docs/media-tv", "//docs.example.test/docs/tv", `"media": links[0]: url`},

		{"missing groups", "    groups: [photos, media]\n", "", `"photos": groups`},
		{"empty groups", "groups: [photos, media]", "groups: []", `"photos": groups`},
		{"undeclared group", "groups: [photos, media]", "groups: [photo]", `"photos": groups: "photo"`},
		{"blank declared group", "  photos: {}", "  photos: {}\n  \"\": {}", "serviceGroups"},

		{"missing icon", "    icon: icons/photos.png\n", "", `"photos": icon`},
		{"icon file not there", "icons/photos.png", "icons/none.png", `"photos": icon`},
		{"icon outside the catalog directory", "icons/photos.png", "../photos.png", `"photos": icon`},
		{"absolute icon path", "icons/photos.png", "/icons/photos.png", `"photos": icon`},
		{"icon of another type", "icons/photos.png", "icons/media.gif", `"photos": icon`},
		{"svg icon with another root", "icons/photos.png", "icons/page.svg", `"photos": icon`},
		{"svg icon cut short", "icons/photos.png", "icons/cut.svg", `"photos": icon`},
		{"svg icon with text before it", "icons/photos.png", "icons/text.svg", `"photos": icon`},
		{"svg icon without a namespace", "icons/photos.png", "icons/bare.svg", `"photos": icon`},
		{"empty svg icon", "icons/photos.png", "icons/empty.svg", `"photos": icon`},
		{"png icon that is not a PNG", "icons/photos.png", "icons/fake.png", `"photos": icon`},

		{"status without a check", "{check: media-check}", "{}", `"media": status`},

		{"missing tier name", "{tier: trusted, ", "{", "trustTiers[1]: tier"},
		{"missing tier group", "{tier: trusted, group: foyer-tier-trusted}", "{tier: trusted}", `trustTiers[1] "trusted": group`},
		{"duplicate tier", "tier: trusted,", "tier: basic,", `trustTiers[1] "basic": tier`},
		{"tier group listed twice", "group: foyer-tier-trusted", "group: foyer-tier-basic", `trustTiers[1] "trusted": group`},
		{"group is both a service group and a tier", "group: foyer-tier-trusted", "group: media", `trustTiers[1] "trusted": group`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if !strings.Contains(valid, tt.old) {
				t.Fatalf("%q is not in the valid catalog", tt.old)
			}
			_, err := catalog.Load(write(t, strings.Replace(valid, tt.old, tt.new, 1)))
			if err == nil {
				t.Fatal("Load accepted the catalog")
			}
			if strings.Contains(err.Error(), "user:pass") {
				t.Errorf("error = %q prints credentials", err)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %q, want it to name %q", err, tt.want)
			}
		})
	}
}

func TestLoadRefusesMissingAndEmptyFiles(t *testing.T) {
	t.Parallel()
	if _, err := catalog.Load(filepath.Join(t.TempDir(), "catalog.yaml")); err == nil {
		t.Error("Load accepted a missing file")
	}
	for _, yaml := range []string{"", "# nothing here\n"} {
		if _, err := catalog.Load(write(t, yaml)); err == nil {
			t.Errorf("Load accepted %q", yaml)
		}
	}
}

func TestLoadRefusesACatalogWithoutServices(t *testing.T) {
	t.Parallel()
	before, _, _ := strings.Cut(valid, "services:")
	for _, yaml := range []string{"{}", "null", "---", "serviceGroups: {}\nservices: []", before} {
		if _, err := catalog.Load(write(t, yaml)); err == nil {
			t.Errorf("Load accepted %q", yaml)
		}
	}
}

func TestLoadAcceptsDocsLinksAndExportedIcons(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ old, new string }{
		{"/docs/media-tv", "/docs/"},
		{"/docs/media-tv", "/docs/media-tv/"},
		{"/docs/media-tv", "/docs/media-tv#sign-in"},
		{"icons/media.svg", "icons/tool.svg"},
	} {
		if _, err := catalog.Load(write(t, strings.Replace(valid, tt.old, tt.new, 1))); err != nil {
			t.Errorf("%s: %v", tt.new, err)
		}
	}
}

func TestLoadReportsEveryProblem(t *testing.T) {
	t.Parallel()
	broken := strings.NewReplacer("https://", "http://", "name: Photos", "name: ''").Replace(valid)
	_, err := catalog.Load(write(t, broken))
	if err == nil {
		t.Fatal("Load accepted the catalog")
	}
	for _, want := range []string{`"media": url`, `"photos": url`, `"photos": name`} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want it to name %q", err, want)
		}
	}
}

func TestTrustTiersMayBeEmpty(t *testing.T) {
	t.Parallel()
	before, rest, _ := strings.Cut(valid, "trustTiers:")
	_, after, _ := strings.Cut(rest, "services:")
	for _, tiers := range []string{"", "trustTiers: []\n"} {
		c := load(t, write(t, before+tiers+"services:"+after))
		if groups, got := c.MapGroups([]string{"media", "foyer-tier-basic"}); len(got) != 0 || len(groups) != 1 {
			t.Errorf("MapGroups = %q, %q", groups, got)
		}
	}
}
