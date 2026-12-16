package config

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"

	"go.yaml.in/yaml/v2"
)

type RoutesConfig struct {
	Routes []RouteConfig `yaml:"routes"`
}

type RouteConfig struct {
	ID          string `yaml:"id"`
	Prefix      string `yaml:"prefix"`
	Upstream    string `yaml:"upstream"`
	StripPrefix string `yaml:"strip_prefix"`
}

type PublicRoutes struct {
	PRoutes []PublicRoute `yaml:"publicroute"`
}

type PublicRoute struct {
	Id     string `yaml:"id"`
	Method string `yaml:"method"`
	Path   string `yaml:"path"`
}

func (pr PublicRoutes) validatePRoute() error {
	if len(pr.PRoutes) == 0 {
		return fmt.Errorf("at least one public route is required")
	}

	seenIds := make(map[string]struct{})
	seenPath := make(map[string]struct{})

	for i, proute := range pr.PRoutes {
		if strings.TrimSpace(proute.Id) == "" {
			return fmt.Errorf("route %d: id is required", i)
		}
		if _, exists := seenIds[proute.Id]; exists {
			return fmt.Errorf("proute %q: duplicate id", proute.Id)
		}
		seenIds[proute.Id] = struct{}{}
		if _, exists := seenPath[proute.Path]; exists {
			return fmt.Errorf("proute %q: duplicate Path", proute.Path)
		}
		seenPath[proute.Path] = struct{}{}

		if proute.Method == "" || (proute.Method != http.MethodPost && proute.Method != http.MethodGet) {
			return fmt.Errorf("proute %q: incorect method or empty", proute.Method)
		}
	}
	return nil
}

func LoadPRoutes(filename string) (PublicRoutes, error) {
	var config PublicRoutes

	date, err := os.ReadFile(filename)
	if err != nil {
		return config, fmt.Errorf("read public routes config: %w", err)
	}
	if err := yaml.UnmarshalStrict(date, &config); err != nil {
		return config, fmt.Errorf("parse public routes config: %w", err)
	}
	if err := config.validatePRoute(); err != nil {
		return config, fmt.Errorf("validate public routes config %w", err)
	}

	return config, nil
}

func LoadRoutes(filename string) (RoutesConfig, error) {
	var config RoutesConfig

	data, err := os.ReadFile(filename)
	if err != nil {
		return config, fmt.Errorf("read routes config: %w", err)
	}

	if err := yaml.UnmarshalStrict(data, &config); err != nil {
		return config, fmt.Errorf("parse routes config: %w", err)
	}

	if err := config.Validate(); err != nil {
		return config, fmt.Errorf("validate routes config: %w", err)
	}

	return config, nil
}

func (c RoutesConfig) Validate() error {
	if len(c.Routes) == 0 {
		return fmt.Errorf("at least one route is required")
	}

	seenIDs := make(map[string]struct{})
	seenPrefixes := make(map[string]struct{})

	for i, route := range c.Routes {
		if strings.TrimSpace(route.ID) == "" {
			return fmt.Errorf("route %d: id is required", i)
		}

		if _, exists := seenIDs[route.ID]; exists {
			return fmt.Errorf("route %q: duplicate id", route.ID)
		}
		seenIDs[route.ID] = struct{}{}

		if err := validatePathPrefix(route.Prefix, false); err != nil {
			return fmt.Errorf("route %q: invalid prefix: %w", route.ID, err)
		}

		if _, exists := seenPrefixes[route.Prefix]; exists {
			return fmt.Errorf("route %q: duplicate prefix %q", route.ID, route.Prefix)
		}
		seenPrefixes[route.Prefix] = struct{}{}

		if err := validateUpstream(route.Upstream); err != nil {
			return fmt.Errorf("route %q: invalid upstream: %w", route.ID, err)
		}

		if err := validatePathPrefix(route.StripPrefix, true); err != nil {
			return fmt.Errorf("route %q: invalid strip_prefix: %w", route.ID, err)
		}
	}

	return nil
}

func validatePathPrefix(value string, allowEmpty bool) error {
	if value == "" && allowEmpty {
		return nil
	}

	if !strings.HasPrefix(value, "/") {
		return fmt.Errorf("must start with /")
	}

	if strings.ContainsAny(value, "?#") {
		return fmt.Errorf("must not contain query or fragment characters")
	}

	if path.Clean(value) != value {
		return fmt.Errorf("must be a clean path")
	}

	return nil
}

func validateUpstream(value string) error {
	u, err := url.Parse(value)
	if err != nil {
		return fmt.Errorf("parse URL: %w", err)
	}

	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("scheme must be http or https")
	}

	if u.Hostname() == "" {
		return fmt.Errorf("hostname is required")
	}

	if u.User != nil {
		return fmt.Errorf("URL credentials are not allowed")
	}

	if u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("query and fragment are not allowed")
	}

	if u.Path != "" && u.Path != "/" {
		return fmt.Errorf("upstream must be an origin URL without a path")
	}

	return nil
}
