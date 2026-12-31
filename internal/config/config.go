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

// YAML tags map the fields. Nodes preserve the original types and spelling
// until validation, so a fractional ID cannot silently become an integer.
type settings struct {
	Repository            yaml.Node `yaml:"repository"`
	Label                 yaml.Node `yaml:"label"`
	TrustedLabelerIDs     yaml.Node `yaml:"trusted_labeler_ids"`
	PollSeconds           yaml.Node `yaml:"poll_seconds"`
	PlannerTimeoutMinutes yaml.Node `yaml:"planner_timeout_minutes"`
}

// Decode reads a single configuration document. Parser diagnostics may
// contain private values, so keep them out of user-facing errors.
func Decode(r io.Reader) (Config, error) {
	decoder := yaml.NewDecoder(r)
	decoder.KnownFields(true)
	var raw settings
	if err := decoder.Decode(&raw); err != nil {
		return Config{}, invalid("invalid YAML configuration, check syntax and unknown or duplicate fields")
	}
	if err := decoder.Decode(&yaml.Node{}); err != io.EOF {
		return Config{}, invalid("expected a single YAML document")
	}
	return raw.validate()
}

func (s *settings) validate() (Config, error) {
	repository, err := parseString(&s.Repository, "repository")
	if err != nil {
		return Config{}, err
	}
	if err := github.ValidateRepository(repository); err != nil {
		return Config{}, err
	}

	policy, err := s.planningPolicy()
	if err != nil {
		return Config{}, err
	}
	interval, err := parseDuration(&s.PollSeconds, "poll_seconds", time.Second, time.Minute)
	if err != nil {
		return Config{}, err
	}
	timeout, err := parseDuration(&s.PlannerTimeoutMinutes, "planner_timeout_minutes", time.Minute, 10*time.Minute)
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
	label, err := parseString(&s.Label, "label")
	if err != nil {
		return planning.Policy{}, err
	}
	ids, err := parseIDs(&s.TrustedLabelerIDs)
	if err != nil {
		return planning.Policy{}, err
	}
	return planning.NewPolicy(label, ids)
}

func parseString(node *yaml.Node, field string) (string, error) {
	if node.Kind != yaml.ScalarNode || node.Tag != "!!str" {
		return "", invalid(field + " must be a string")
	}
	return node.Value, nil
}

func parseIDs(node *yaml.Node) ([]int64, error) {
	if node.Kind != yaml.SequenceNode || node.Tag != "!!seq" {
		return nil, invalid("trusted_labeler_ids must be a list")
	}
	ids := make([]int64, 0, len(node.Content))
	for _, item := range node.Content {
		id, err := positiveInteger(item, "trusted_labeler_ids")
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func parseDuration(node *yaml.Node, field string, unit, fallback time.Duration) (time.Duration, error) {
	if node.IsZero() {
		return fallback, nil
	}
	count, err := positiveInteger(node, field)
	if err != nil {
		return 0, err
	}
	if count > math.MaxInt64/int64(unit) {
		return 0, invalid(field + " exceeds the duration limit")
	}
	return time.Duration(count) * unit, nil
}

func positiveInteger(node *yaml.Node, field string) (int64, error) {
	n, err := strconv.ParseInt(node.Value, 10, 64)
	if node.Kind != yaml.ScalarNode || node.Tag != "!!int" || err != nil || n <= 0 || strconv.FormatInt(n, 10) != node.Value {
		return 0, invalid(field + " requires positive decimal integers")
	}
	return n, nil
}

func invalid(message string) error { return apperr.New(apperrcodes.InvalidConfiguration, message) }
