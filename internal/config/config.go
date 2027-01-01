// Package config loads Cypher settings without contacting external services.
package config

import (
	"errors"
	"io"
	"math"
	"os"
	"strings"
	"time"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/domain/planning"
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
	Repository            string    `yaml:"repository"`
	PlanningReadyLabel    string    `yaml:"planning_ready_label"`
	TrustedLabelerIDs     []*string `yaml:"trusted_labeler_ids"`
	PollSeconds           int       `yaml:"poll_seconds"`
	PlannerTimeoutMinutes int       `yaml:"planner_timeout_minutes"`
}

// Decode reads a single configuration document. Parser diagnostics may
// contain private values, so keep them out of user-facing errors.
func Decode(r io.Reader) (Config, error) {
	decoder := yaml.NewDecoder(r)
	decoder.KnownFields(true)
	raw := settings{PollSeconds: 60, PlannerTimeoutMinutes: 10}
	if err := decoder.Decode(&raw); err != nil {
		return Config{}, invalid("invalid YAML configuration, check syntax and unknown or duplicate fields")
	}
	if err := decoder.Decode(&yaml.Node{}); err != io.EOF {
		return Config{}, invalid("expected a single YAML document")
	}
	return raw.validate()
}

func (s *settings) validate() (Config, error) {
	if strings.TrimSpace(s.Repository) == "" {
		return Config{}, invalid("repository is required")
	}

	policy, err := s.planningPolicy()
	if err != nil {
		return Config{}, err
	}
	interval, err := duration(s.PollSeconds, "poll_seconds", time.Second)
	if err != nil {
		return Config{}, err
	}
	timeout, err := duration(s.PlannerTimeoutMinutes, "planner_timeout_minutes", time.Minute)
	if err != nil {
		return Config{}, err
	}

	return Config{
		Repository:     s.Repository,
		Policy:         policy,
		PollInterval:   interval,
		PlannerTimeout: timeout,
	}, nil
}

func (s *settings) planningPolicy() (planning.Policy, error) {
	ids := make([]string, len(s.TrustedLabelerIDs))
	for i, id := range s.TrustedLabelerIDs {
		if id == nil {
			return planning.Policy{}, invalid("trusted_labeler_ids cannot contain null")
		}
		ids[i] = *id
	}
	return planning.NewPolicy(s.PlanningReadyLabel, ids)
}

func duration(count int, field string, unit time.Duration) (time.Duration, error) {
	if count <= 0 {
		return 0, invalid(field + " must be positive")
	}
	if int64(count) > math.MaxInt64/int64(unit) {
		return 0, invalid(field + " exceeds the duration limit")
	}
	return time.Duration(count) * unit, nil
}

func invalid(message string) error { return apperr.New(apperrcodes.InvalidConfiguration, message) }
