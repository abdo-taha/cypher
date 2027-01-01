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

type IssueSource struct {
	Type       string `yaml:"type"`
	Repository string `yaml:"repository"`
}

type Repository struct {
	Type   string
	Name   string
	Branch string
}

type repositorySettings struct {
	Type   string  `yaml:"type"`
	Name   string  `yaml:"name"`
	Branch *string `yaml:"branch"`
}

type Storage struct {
	Type string `yaml:"type"`
	Path string `yaml:"path"`
}

// Config holds common settings. Bootstrap validates provider-specific options.
type Config struct {
	IssueSource    IssueSource
	Repository     Repository
	Storage        Storage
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
	IssueSource IssueSource         `yaml:"issue_source"`
	Repository  *repositorySettings `yaml:"repository"`
	Storage     *Storage            `yaml:"storage"`
	Planning    planningSettings    `yaml:"planning"`
	PollSeconds int                 `yaml:"poll_seconds"`
}

type planningSettings struct {
	ReadyLabel        string    `yaml:"ready_label"`
	TrustedLabelerIDs []*string `yaml:"trusted_labeler_ids"`
	TimeoutMinutes    int       `yaml:"timeout_minutes"`
}

// Decode reads a single configuration document. Parser diagnostics may
// contain private values, so keep them out of user-facing errors.
func Decode(r io.Reader) (Config, error) {
	decoder := yaml.NewDecoder(r)
	decoder.KnownFields(true)
	raw := settings{PollSeconds: 60, Planning: planningSettings{TimeoutMinutes: 10}}
	if err := decoder.Decode(&raw); err != nil {
		return Config{}, invalid("invalid YAML configuration, check nested settings in cypher.example.yaml, syntax and unknown or duplicate fields")
	}
	if err := decoder.Decode(&yaml.Node{}); err != io.EOF {
		return Config{}, invalid("expected a single YAML document")
	}
	return raw.validate()
}

func (s *settings) validate() (Config, error) {
	if strings.TrimSpace(s.IssueSource.Type) == "" {
		return Config{}, invalid("issue_source.type is required")
	}
	var target Repository
	if s.Repository != nil {
		if strings.TrimSpace(s.Repository.Type) == "" {
			return Config{}, invalid("repository.type is required")
		}
		target = Repository{Type: s.Repository.Type, Name: s.Repository.Name}
		if s.Repository.Branch != nil {
			if strings.TrimSpace(*s.Repository.Branch) == "" {
				return Config{}, invalid("repository.branch cannot be blank")
			}
			target.Branch = *s.Repository.Branch
		}
	}
	var storage Storage
	if s.Storage != nil {
		if strings.TrimSpace(s.Storage.Type) == "" {
			return Config{}, invalid("storage.type is required")
		}
		storage = *s.Storage
	}

	policy, err := s.Planning.policy()
	if err != nil {
		return Config{}, err
	}
	interval, err := duration(s.PollSeconds, "poll_seconds", time.Second)
	if err != nil {
		return Config{}, err
	}
	timeout, err := duration(s.Planning.TimeoutMinutes, "planning.timeout_minutes", time.Minute)
	if err != nil {
		return Config{}, err
	}

	return Config{
		IssueSource:    s.IssueSource,
		Repository:     target,
		Storage:        storage,
		Policy:         policy,
		PollInterval:   interval,
		PlannerTimeout: timeout,
	}, nil
}

func (s *planningSettings) policy() (planning.Policy, error) {
	ids := make([]string, len(s.TrustedLabelerIDs))
	for i, id := range s.TrustedLabelerIDs {
		if id == nil {
			return planning.Policy{}, invalid("trusted_labeler_ids cannot contain null")
		}
		ids[i] = *id
	}
	return planning.NewPolicy(s.ReadyLabel, ids)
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
