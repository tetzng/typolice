package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/tetzng/typolice"
	"github.com/tetzng/typolice/internal/dictionary"
)

type glossaryCandidates struct {
	aliases map[string][]string
	origin  map[string]glossaryOrigin
}

type glossaryOrigin struct {
	line      int
	preferred string
}

func readGlossary(path string) (glossaryCandidates, error) {
	var result glossaryCandidates
	const limit = 256 << 10
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return result, errors.New("expected a regular CSV file up to 256 KiB")
	}
	f, err := os.Open(path) // #nosec G304 -- The caller selects the file with --import-glossary.
	if err != nil {
		return result, errors.New("cannot open CSV file")
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if errors.Join(err, f.Close()) != nil || len(data) > limit {
		return result, errors.New("cannot read CSV file")
	}
	if !utf8.Valid(data) {
		return result, errors.New("expected UTF-8 CSV")
	}

	r := csv.NewReader(bytes.NewReader(data))
	header, err := r.Read()
	hasID := slices.Equal(header, []string{"preferred", "alias", "id"})
	if err != nil || (!hasID && !slices.Equal(header, []string{"preferred", "alias"})) {
		return result, errors.New("expected header preferred,alias or preferred,alias,id")
	}
	result.aliases = make(map[string][]string)
	result.origin = make(map[string]glossaryOrigin)
	for {
		row, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return result, err
		}
		line, _ := r.FieldPos(0)
		for _, field := range row {
			if field == "" || field != strings.TrimSpace(field) || strings.ContainsFunc(field, unicode.IsControl) {
				return result, fmt.Errorf("line %d: expected nonempty fields without surrounding spaces or control characters", line)
			}
		}
		preferred, alias := row[0], row[1]
		if previous, ok := result.origin[alias]; ok {
			if previous.preferred == preferred {
				return result, fmt.Errorf("line %d: duplicate alias from line %d", line, previous.line)
			}
			return result, fmt.Errorf("line %d: alias conflicts with line %d", line, previous.line)
		}
		result.aliases[preferred] = append(result.aliases[preferred], alias)
		result.origin[alias] = glossaryOrigin{line, preferred}
	}
	if len(result.origin) == 0 {
		return result, errors.New("expected at least one data row")
	}
	return result, nil
}

func importGlossary(path string, stdout, stderr io.Writer) error {
	candidates, err := readGlossary(path)
	if err != nil {
		return err
	}
	data, err := json.Marshal(candidates.aliases)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	var budget dictionary.Budget
	dict, err := budget.Read(bytes.NewReader(data))
	if err != nil {
		return err
	}
	checker := typolice.NewChecker()
	for i, preferred := range slices.Sorted(maps.Keys(dict)) {
		for j, alias := range dict[preferred] {
			line := candidates.origin[alias].line
			if d, _ := checker.InspectAlias(alias); d.RuleID != "" {
				if d.Preferred == preferred {
					return fmt.Errorf("line %d: alias duplicates a built-in rule", line)
				}
				return fmt.Errorf("line %d: alias conflicts with a built-in rule", line)
			}
			if _, err := fmt.Fprintf(stderr, "glossary line %d: sorted key %d, alias %d\n", line, i+1, j+1); err != nil {
				return errors.New("cannot write glossary origins")
			}
		}
	}
	if err := typolice.ValidateOverlays(dict); err != nil {
		return err
	}
	if _, err := stdout.Write(data); err != nil {
		return errors.New("cannot write candidate dictionary")
	}
	return nil
}
