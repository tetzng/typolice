// Command dictcheck compares two repositories' preferred names with the current prose matcher.
package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/tetzng/typolice/internal/dictionary"
	"github.com/tetzng/typolice/internal/prose"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: dictcheck BASE_DIR CANDIDATE_DIR")
		os.Exit(2)
	}
	if err := run(os.DirFS(os.Args[1]), os.DirFS(os.Args[2]), os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(base, candidate fs.FS, output io.Writer) error {
	report, err := compare(base, candidate)
	if _, writeErr := io.WriteString(output, report); writeErr != nil {
		return errors.Join(err, fmt.Errorf("write report: %w", writeErr))
	}
	return err
}

func preferred(root fs.FS) (prose.Names, error) {
	data, err := fs.ReadFile(root, "data/preferred.json")
	if err != nil {
		return prose.Names{}, err
	}
	return prose.DecodeNames(data)
}

func legacyNames(root fs.FS, path string, examples map[string]bool) ([]string, error) {
	data, err := fs.ReadFile(root, path)
	if err != nil {
		return nil, err
	}
	dict, err := dictionary.Decode(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for _, variants := range dict {
		for _, variant := range variants {
			examples[variant] = true
		}
	}
	return slices.Sorted(maps.Keys(dict)), nil
}

// Older archives store preferred names only as keys in the two literal dictionaries.
func baseline(root fs.FS, examples map[string]bool) (prose.Names, error) {
	general, err := legacyNames(root, "data/format_variants.json", examples)
	if err != nil {
		return prose.Names{}, err
	}
	services, err := legacyNames(root, "data/aws_service_names.json", examples)
	if err != nil {
		return prose.Names{}, err
	}
	names, err := preferred(root)
	if errors.Is(err, fs.ErrNotExist) {
		return prose.Names{General: general, Services: services}, nil
	}
	return names, err
}

func compare(base, candidate fs.FS) (string, error) {
	examples := make(map[string]bool)
	old, err := baseline(base, examples)
	if err != nil {
		return "", fmt.Errorf("base: %w", err)
	}
	before, err := prose.New(old)
	if err != nil {
		return "", fmt.Errorf("base: %w", err)
	}
	next, err := preferred(candidate)
	if err != nil {
		return "", fmt.Errorf("candidate: %w", err)
	}

	var report strings.Builder
	for _, group := range []struct {
		kind      string
		old, next []string
	}{
		{"general", old.General, next.General},
		{"services", old.Services, next.Services},
	} {
		for _, name := range group.old {
			if _, ok := slices.BinarySearch(group.next, name); !ok {
				fmt.Fprintf(&report, "- %s %q\n", group.kind, name)
			}
		}
		for _, name := range group.next {
			if _, ok := slices.BinarySearch(group.old, name); !ok {
				fmt.Fprintf(&report, "+ %s %q\n", group.kind, name)
			}
		}
		for _, name := range slices.Concat(group.old, group.next) {
			examples[name] = true
			examples[strings.ToLower(name)] = true
			examples[strings.ToUpper(name)] = true
			examples[strings.ReplaceAll(name, " ", "")] = true
		}
	}

	for _, name := range slices.Concat(old.Services, next.Services) {
		_, suffix, _ := strings.Cut(name, " ")
		examples["AWS "+suffix] = true
		examples["Amazon "+suffix] = true
	}

	after, err := prose.New(next)
	if err != nil {
		return report.String(), fmt.Errorf("candidate: %w", err)
	}
	for _, input := range slices.Sorted(maps.Keys(examples)) {
		a, b := before.Scan(input), after.Scan(input)
		if !slices.Equal(a, b) {
			fmt.Fprintf(&report, "%q: %v -> %v\n", input, describe(a), describe(b))
		}
	}
	return report.String(), nil
}

func describe(matches []prose.Match) []string {
	var descriptions []string
	for _, m := range matches {
		descriptions = append(descriptions, fmt.Sprintf("%d:%d %q", m.Start, m.End, m.Preferred))
	}
	return descriptions
}
