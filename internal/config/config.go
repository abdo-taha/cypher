// Package config loads Cypher settings without contacting external services.
package config

import (
	"errors"
	"io"
	"math"
	"os"
	"strconv"
	"time"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/github"
	"github.com/abdo-taha/cypher/internal/planning"
	"go.yaml.in/yaml/v3"
)

// Config contains validated settings for one repository.
type Config struct {
	Repository     string
	Policy         planning.Policy
	PollInterval   time.Duration
	PlannerTimeout time.Duration
}

// Load reads a local configuration file.
func Load(path string) (Config, error) {
	file, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Config{}, invalid("configuration file not found: " + path)
		}
		return Config{}, invalid("cannot open configuration file: " + path)
	}
	defer file.Close()
	cfg, err := Decode(file)
	return cfg, apperr.Wrap(err, "load "+path)
}

type settings struct {
	Repository            yamlString    `yaml:"repository"`
	Label                 yamlString    `yaml:"label"`
	TrustedLabelerIDs     []*decimalInt `yaml:"trusted_labeler_ids"`
	PollSeconds           *decimalInt   `yaml:"poll_seconds"`
	PlannerTimeoutMinutes *decimalInt   `yaml:"planner_timeout_minutes"`
}

// Decode reads a single configuration document. Parser diagnostics may
// contain private values, so keep them out of user-facing errors.
func Decode(r io.Reader) (Config, error) {
	decoder := yaml.NewDecoder(r)
	decoder.KnownFields(true)
	// Omitted fields retain defaults. Explicit nulls clear the pointers.
	pollSeconds, timeoutMinutes := decimalInt(60), decimalInt(10)
	raw := settings{PollSeconds: &pollSeconds, PlannerTimeoutMinutes: &timeoutMinutes}
	if err := decoder.Decode(&raw); err != nil {
		var failure *apperr.Error
		if errors.As(err, &failure) {
			return Config{}, failure
		}
		return Config{}, invalid("invalid YAML configuration, check syntax and unknown or duplicate fields")
	}
	if err := decoder.Decode(&yaml.Node{}); err != io.EOF {
		return Config{}, invalid("expected a single YAML document")
	}
	return raw.validate()
}

func (s *settings) validate() (Config, error) {
	repository := string(s.Repository)
	if err := github.ValidateRepository(repository); err != nil {
		return Config{}, err
	}

	policy, err := s.planningPolicy()
	if err != nil {
		return Config{}, err
	}
	interval, err := s.PollSeconds.duration("poll_seconds", time.Second)
	if err != nil {
		return Config{}, err
	}
	timeout, err := s.PlannerTimeoutMinutes.duration("planner_timeout_minutes", time.Minute)
	if err != nil {
		return Config{}, err
	}

	return Config{
		Repository:     repository,
		Policy:         policy,
		PollInterval:   interval,
		PlannerTimeout: timeout,
	}, nil
}

func (s *settings) planningPolicy() (planning.Policy, error) {
	ids := make([]int64, len(s.TrustedLabelerIDs))
	for i, id := range s.TrustedLabelerIDs {
		if id == nil {
			return planning.Policy{}, invalid("trusted_labeler_ids cannot contain null")
		}
		ids[i] = int64(*id)
	}
	return planning.NewPolicy(string(s.Label), ids)
}

// yamlString prevents YAML from silently converting numbers or booleans to text.
type yamlString string

func (s *yamlString) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.ScalarNode || node.Tag != "!!str" {
		return invalid("repository and label must be strings")
	}
	*s = yamlString(node.Value)
	return nil
}

// decimalInt rejects fractional and octal input before YAML can change its value.
type decimalInt int64

func (d *decimalInt) UnmarshalYAML(node *yaml.Node) error {
	n, err := strconv.ParseInt(node.Value, 10, 64)
	if node.Kind != yaml.ScalarNode || node.Tag != "!!int" || err != nil || strconv.FormatInt(n, 10) != node.Value {
		return invalid("IDs and time settings require decimal integers")
	}
	*d = decimalInt(n)
	return nil
}

func (d *decimalInt) duration(field string, unit time.Duration) (time.Duration, error) {
	if d == nil || *d <= 0 {
		return 0, invalid(field + " must be positive")
	}
	if int64(*d) > math.MaxInt64/int64(unit) {
		return 0, invalid(field + " exceeds the duration limit")
	}
	return time.Duration(*d) * unit, nil
}

func invalid(message string) error { return apperr.New(apperrcodes.InvalidConfiguration, message) }
