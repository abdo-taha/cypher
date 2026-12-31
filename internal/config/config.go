// Package config loads Cypher settings without contacting external services.
package config

import (
	"errors"
	"fmt"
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

// Decode reads exactly one YAML mapping. Parser diagnostics can include
// private configuration values, so only report field names or line numbers.
func Decode(r io.Reader) (Config, error) {
	decoder := yaml.NewDecoder(r)
	var doc yaml.Node
	if err := decoder.Decode(&doc); err != nil || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return Config{}, invalid("expected a YAML mapping")
	}
	if err := decoder.Decode(&yaml.Node{}); err != io.EOF {
		return Config{}, invalid("expected a single YAML document")
	}
	return parseFields(doc.Content[0].Content)
}

type settings struct {
	repository     string
	label          string
	ids            []int64
	pollInterval   time.Duration
	plannerTimeout time.Duration
}

func parseFields(nodes []*yaml.Node) (Config, error) {
	raw := settings{pollInterval: time.Minute, plannerTimeout: 10 * time.Minute}
	seen := make(map[string]bool)
	for i := 0; i < len(nodes); i += 2 {
		key, value := nodes[i], nodes[i+1]
		if key.Kind != yaml.ScalarNode || key.Tag != "!!str" || seen[key.Value] {
			return Config{}, invalid(fmt.Sprintf("invalid or duplicate key at line %d", key.Line))
		}
		seen[key.Value] = true
		if err := raw.set(key, value); err != nil {
			return Config{}, err
		}
	}
	return raw.validate()
}

func (s *settings) set(key, value *yaml.Node) error {
	var err error
	switch key.Value {
	case "repository":
		s.repository, err = parseString(value, key.Value)
	case "label":
		s.label, err = parseString(value, key.Value)
	case "trusted_labeler_ids":
		s.ids, err = parseIDs(value)
	case "poll_seconds":
		s.pollInterval, err = parseDuration(value, key.Value, time.Second)
	case "planner_timeout_minutes":
		s.plannerTimeout, err = parseDuration(value, key.Value, time.Minute)
	default:
		return invalid(fmt.Sprintf("unknown configuration field at line %d", key.Line))
	}
	return err
}

func (s settings) validate() (Config, error) {
	if err := github.ValidateRepository(s.repository); err != nil {
		return Config{}, err
	}
	policy, err := planning.NewPolicy(s.label, s.ids)
	if err != nil {
		return Config{}, err
	}
	return Config{Repository: s.repository, Policy: policy, PollInterval: s.pollInterval, PlannerTimeout: s.plannerTimeout}, nil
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

func parseDuration(node *yaml.Node, field string, unit time.Duration) (time.Duration, error) {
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
