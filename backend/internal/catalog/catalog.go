// Package catalog reads the Service catalog: the services Foyer shows, the
// Service groups that see each one, and the groups that grant Trust tiers.
package catalog

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Catalog is a valid Service catalog. It never changes after Load, so it is
// safe for concurrent use. Callers must not modify what it returns.
type Catalog struct {
	services      []Service
	serviceGroups map[string]struct{}
	trustTiers    []trustTier
}

// Service is one entry of the catalog.
type Service struct {
	ID          string // stable slug that statuses, Notices and docs refer to
	Name        string
	Description string // may be empty
	Icon        Icon
	URL         string   // absolute https
	Groups      []string // the Service groups that see it, at least one
	Links       []Link
	StatusCheck string // the uptime checker's endpoint key; empty if it has none
}

// Icon is a service's icon file, read at startup.
type Icon struct {
	ContentType string // image/svg+xml or image/png
	Data        []byte
}

// Link is an extra link of a service, such as an app or a guide.
type Link struct {
	Label string
	URL   string // absolute https, or a /docs/... path in the Portal
}

type trustTier struct {
	Tier  string `yaml:"tier"`
	Group string `yaml:"group"`
}

// Load reads the catalog file at path and the icon files next to it. YAML
// problems, such as an unknown field, are reported first and on their own.
// Otherwise the error lists every invalid entry. If the catalog file can't be read, the error
// is an *fs.PathError.
func Load(path string) (*Catalog, error) {
	content, err := os.ReadFile(path) //nolint:gosec // The deployer chooses the path.
	if err != nil {
		return nil, err
	}
	// Checked first, because some YAML errors quote the content, and path may
	// name a secret file by mistake.
	var root yaml.Node
	if err := yaml.Unmarshal(content, &root); err != nil {
		if strings.Contains(err.Error(), "unknown anchor") {
			return nil, errors.New("yaml: an alias, written *name, has no anchor")
		}
		return nil, err
	}
	if len(root.Content) == 0 || root.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New("the file doesn't hold a YAML mapping")
	}

	var f file
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	decoder.KnownFields(true)
	if err := decoder.Decode(&f); err != nil {
		return nil, err
	}
	if err := decoder.Decode(new(yaml.Node)); !errors.Is(err, io.EOF) {
		return nil, errors.New("the file must hold one YAML document")
	}
	return f.build(filepath.Dir(path))
}

// Services returns every service, in catalog order.
func (c *Catalog) Services() []Service {
	return c.services
}

// VisibleTo returns the services a Member in serviceGroups sees, in catalog
// order: those that list at least one of the groups.
func (c *Catalog) VisibleTo(serviceGroups []string) []Service {
	var visible []Service
	for _, service := range c.services {
		if slices.ContainsFunc(service.Groups, func(group string) bool {
			return slices.Contains(serviceGroups, group)
		}) {
			visible = append(visible, service)
		}
	}
	return visible
}

// MapGroups maps the identity provider's groups claim to a Member's Service
// groups, in claim order, and the names of their Trust tiers, lowest first. It
// drops groups the catalog doesn't name.
func (c *Catalog) MapGroups(claim []string) (serviceGroups, trustTiers []string) {
	for _, group := range claim {
		if _, declared := c.serviceGroups[group]; declared && !slices.Contains(serviceGroups, group) {
			serviceGroups = append(serviceGroups, group)
		}
	}
	for _, tier := range c.trustTiers {
		if slices.Contains(claim, tier.Group) {
			trustTiers = append(trustTiers, tier.Tier)
		}
	}
	return serviceGroups, trustTiers
}

// problems collects what is wrong with a catalog.
type problems []error

func (p *problems) add(entry, format string, args ...any) {
	*p = append(*p, errors.New(entry+": "+fmt.Sprintf(format, args...)))
}
