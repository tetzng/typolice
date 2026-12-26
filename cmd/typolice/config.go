package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/tetzng/typolice"
	"github.com/tetzng/typolice/internal/dictionary"
)

type projectConfig struct {
	project typolice.Project
	exclude map[string]bool
	paths   []string
	dir     string
}

func (cfg *projectConfig) setAbbreviations(enabled bool) {
	if enabled {
		if cfg.project.Rules[typolice.RuleAbbreviation] == "off" {
			delete(cfg.project.Rules, typolice.RuleAbbreviation)
		}
		return
	}
	cfg.project.Rules[typolice.RuleAbbreviation] = "off"
}

func (cfg projectConfig) excludes(path string) bool {
	if path == "" || len(cfg.exclude) == 0 {
		return false
	}
	abs, err := filepath.Abs(path)
	return err == nil && cfg.exclude[abs]
}

func loadProject(path string, budget *dictionary.Budget) (projectConfig, error) {
	var cfg projectConfig
	const limit = 64 << 10
	info, err := os.Stat(path) // #nosec G703 -- The caller selects the project file with --config.
	if err != nil || !info.Mode().IsRegular() {
		return cfg, errors.New("expected a regular config file")
	}
	f, err := os.Open(path) // #nosec G304 G703 -- The caller selects this file with --config.
	if err != nil {
		return cfg, errors.New("cannot open config")
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if errors.Join(err, f.Close()) != nil {
		return cfg, errors.New("cannot read config")
	}
	if len(data) > limit {
		return cfg, errors.New("config exceeds 64 KiB")
	}
	if !utf8.Valid(data) || !json.Valid(data) {
		return cfg, errors.New("expected UTF-8 JSON")
	}
	dir, err := filepath.Abs(filepath.Dir(path))
	if err != nil {
		return cfg, errors.New("cannot resolve config directory")
	}

	cfg.project.Rules = make(map[typolice.RuleID]string)
	cfg.dir = dir
	err = readObject(data, func(key string, value json.RawMessage) error {
		return cfg.apply(key, value, budget)
	})
	if err != nil || len(cfg.paths) == 0 {
		return cfg, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return cfg, errors.New("cannot open config directory")
	}
	defer func() { _ = root.Close() }()
	for i, name := range cfg.paths {
		info, err := root.Stat(name)
		if err != nil || !info.Mode().IsRegular() {
			return cfg, fmt.Errorf("expected regular project dictionary %d", i+1)
		}
		file, err := root.Open(name)
		if err != nil {
			return cfg, fmt.Errorf("cannot open project dictionary %d", i+1)
		}
		dict, err := budget.Read(file)
		if errors.Join(err, file.Close()) != nil {
			return cfg, fmt.Errorf("cannot read or validate project dictionary %d", i+1)
		}
		cfg.project.Dictionaries = append(cfg.project.Dictionaries, dict)
	}
	return cfg, nil
}

func (cfg *projectConfig) apply(key string, value json.RawMessage, budget *dictionary.Budget) error {
	switch key {
	case "builtins":
		names, err := configList(value)
		if err != nil {
			return err
		}
		cfg.project.SkipGeneral, cfg.project.SkipAWS = true, true
		for _, name := range names {
			switch name {
			case "general":
				cfg.project.SkipGeneral = false
			case "aws":
				cfg.project.SkipAWS = false
			default:
				return errors.New("unknown built-in dictionary")
			}
		}
	case "dictionaries", "exclude":
		files, err := configList(value)
		if err != nil {
			return err
		}
		for i, file := range files {
			local, err := filepath.Localize(file)
			if err != nil || local == "." {
				return errors.New("expected clean config-relative file paths")
			}
			files[i] = local
		}
		if key == "dictionaries" {
			cfg.paths = files
		} else {
			cfg.exclude = make(map[string]bool, len(files))
			for _, file := range files {
				cfg.exclude[filepath.Join(cfg.dir, file)] = true
			}
		}
	case "allowTabs":
		if string(value) != "true" && string(value) != "false" {
			return errors.New("allowTabs expects a boolean")
		}
		cfg.project.AllowTabs = string(value) == "true"
	case "normalize":
		cfg.project.Normalize = make(map[string][]string)
		return readObject(value, func(name string, raw json.RawMessage) error {
			options, err := configList(raw)
			if err != nil {
				return err
			}
			cfg.project.Normalize[name] = options
			return nil
		})
	case "requiredSpaces":
		cfg.project.RequiredSpaces = make(map[string][]int)
		return readObject(value, func(name string, raw json.RawMessage) error {
			var positions []int
			if err := json.Unmarshal(raw, &positions); err != nil || positions == nil {
				return errors.New("requiredSpaces expects arrays of integers")
			}
			cfg.project.RequiredSpaces[name] = positions
			return nil
		})
	case "jaUsage":
		dict, err := budget.Read(bytes.NewReader(value))
		if err != nil {
			return fmt.Errorf("jaUsage: %w", err)
		}
		cfg.project.JAUsage = dict
	case "allow":
		allowed, err := dictionary.Decode(value)
		if err != nil {
			return fmt.Errorf("allow: %w", err)
		}
		cfg.project.Allow = make(map[string]string)
		for preferred, aliases := range allowed {
			for _, alias := range aliases {
				cfg.project.Allow[alias] = preferred
			}
		}
	case "rules":
		return readObject(value, func(id string, raw json.RawMessage) error {
			var level string
			if err := json.Unmarshal(raw, &level); err != nil || (level != "off" && level != "high" && level != "review") {
				return errors.New("expected a rule level")
			}
			cfg.project.Rules[typolice.RuleID(id)] = level
			return nil
		})
	default:
		return errors.New("unknown config field")
	}
	return nil
}

func configList(raw json.RawMessage) ([]string, error) {
	var values []string
	if err := json.Unmarshal(raw, &values); err != nil || values == nil {
		return nil, errors.New("expected an array of strings")
	}
	seen := make(map[string]bool, len(values))
	for _, v := range values {
		if strings.TrimSpace(v) == "" || seen[v] {
			return nil, errors.New("empty or duplicate config item")
		}
		seen[v] = true
	}
	return values, nil
}

func readObject(raw json.RawMessage, field func(string, json.RawMessage) error) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if token, err := dec.Token(); err != nil || token != json.Delim('{') {
		return errors.New("expected a config object")
	}
	seen := map[string]bool{}
	for dec.More() {
		token, err := dec.Token()
		key, ok := token.(string)
		if err != nil || !ok || seen[key] {
			return errors.New("invalid or duplicate config field")
		}
		seen[key] = true
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return errors.New("invalid config value")
		}
		if err := field(key, value); err != nil {
			return err
		}
	}
	return nil
}
