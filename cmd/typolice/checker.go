package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/tetzng/typolice"
	"github.com/tetzng/typolice/internal/dictionary"
)

type loadedChecker struct {
	checker  *typolice.Checker
	config   projectConfig
	overlays []map[string][]string
}

func (a *arguments) loadChecker() (*loadedChecker, error) {
	var budget dictionary.Budget
	var cfg projectConfig
	var err error
	if a.configPath != "" {
		cfg, err = loadProject(a.configPath, &budget)
		if err != nil {
			return nil, fmt.Errorf("error loading config: %w", err)
		}
		if a.abbreviationsSet {
			cfg.setAbbreviations(a.abbreviations)
		}
	}
	var overlays []map[string][]string
	for _, path := range a.dictionaryPaths {
		path = strings.TrimSpace(path)
		if path == "" {
			continue
		}

		overlay, err := loadDictionaryOverlay(path, &budget)
		if err != nil {
			if a.inspect != "" || a.redact || a.preview || a.fix {
				var pathErr *os.PathError
				if errors.As(err, &pathErr) {
					return nil, fmt.Errorf("cannot read command-line dictionary %d", len(overlays)+1)
				}
				return nil, fmt.Errorf("command-line dictionary %d: %w", len(overlays)+1, err)
			}
			return nil, fmt.Errorf("error loading dictionary %s: %w", path, err)
		}

		overlays = append(overlays, overlay)
	}

	var checker *typolice.Checker
	cfg.project.FoldWidth, cfg.project.NFC = a.foldWidth, a.nfc
	cfg.project.CheckGlyphs = a.checkGlyphs
	cfg.project.Glossary, cfg.project.AsOf = a.glossary, a.asOf
	if a.configPath != "" || a.foldWidth || a.nfc || a.checkGlyphs || a.glossary != "" || a.asOf != "" {
		checker, err = cfg.project.NewChecker(a.prose, overlays...)
		if err != nil && a.configPath == "" {
			return nil, err
		}
		if err != nil {
			return nil, fmt.Errorf("error loading config: %w", err)
		}
	} else {
		validate := typolice.ValidateOverlays
		newChecker := typolice.NewChecker
		if a.prose {
			validate = typolice.ValidateProseOverlays
			newChecker = typolice.NewProseChecker
		}
		if len(overlays) > 0 {
			if err := validate(overlays...); err != nil {
				return nil, err
			}
		}
		checker = newChecker(overlays...)
	}
	if a.format != "" {
		checker, err = checker.WithFormat(a.format)
		if err != nil {
			return nil, err
		}
	}
	if len(a.checks) > 0 {
		checker, err = checker.WithChecks(a.checks...)
		if err != nil {
			return nil, err
		}
	}
	if !a.abbreviations {
		checker = checker.WithoutAbbreviations()
	}

	return &loadedChecker{checker: checker, config: cfg, overlays: overlays}, nil
}

func loadDictionaryOverlay(path string, budget *dictionary.Budget) (map[string][]string, error) {
	file, err := os.Open(path) // #nosec G304 G703 -- The caller selects the dictionary with --dictionary or --dict.
	if err != nil {
		return nil, err
	}

	overlay, err := budget.Read(file)
	if err := errors.Join(err, file.Close()); err != nil {
		return nil, err
	}
	return overlay, nil
}
