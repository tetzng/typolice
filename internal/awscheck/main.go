// Command awscheck compares local AWS reference snapshots with reviewed spellings.
package main

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tetzng/typolice/internal/prose"
)

const (
	docs     = "https://docs.aws.amazon.com/"
	overview = docs + "whitepapers/latest/aws-overview/"
)

var sources = map[string]string{
	"gamelift.html":                  "https://aws.amazon.com/gamelift/",
	"iam.md":                         docs + "service-authorization/latest/reference/reference_policies_actions-resources-contextkeys.md",
	"index.md":                       docs + "index.md",
	"shutdown.md":                    docs + "general/latest/gr/full_shutdown_services.md",
	"glossary.md":                    docs + "glossary/latest/reference/glos-chap.md",
	"CloudEndure-Concepts.md":        docs + "drs/latest/userguide/CloudEndure-Concepts.md",
	"Welcome.md":                     docs + "evs/latest/APIReference/Welcome.md",
	"definitions.md":                 docs + "wellarchitected/latest/end-user-computing-lens/definitions.md",
	"vpn.html":                       "https://aws.amazon.com/vpn/features/",
	"iamcompare.html":                "https://aws.amazon.com/compare/iam-and-iam-identity-center/",
	"analytics.md":                   overview + "analytics.md",
	"aws-cost-management.md":         overview + "aws-cost-management.md",
	"compute-services.md":            overview + "compute-services.md",
	"containers.md":                  overview + "containers.md",
	"database.md":                    overview + "database.md",
	"internet-of-things-services.md": overview + "internet-of-things-services.md",
	"machine-learning.md":            overview + "machine-learning.md",
	"management-governance.md":       overview + "management-governance.md",
	"migration-services.md":          overview + "migration-services.md",
	"networking-services.md":         overview + "networking-services.md",
	"security-services.md":           overview + "security-services.md",
	"storage-services.md":            overview + "storage-services.md",
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: awscheck -sources | SNAPSHOT_DIR")
		os.Exit(2)
	}
	if err := run(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(arg string) error {
	if arg == "-sources" {
		for _, name := range slices.Sorted(maps.Keys(sources)) {
			if _, err := fmt.Println(name, sources[name]); err != nil {
				return err
			}
		}
		return nil
	}
	rows, err := load(os.DirFS("."))
	if err != nil {
		return err
	}
	report, err := compare(rows, os.DirFS(arg))
	if err != nil {
		return err
	}
	_, err = fmt.Print(report)
	return err
}

type entry struct {
	preferred, source, key, observed string
}

var (
	iamKey   = regexp.MustCompile(`^list_[a-zA-Z0-9_.-]+\.md$`)
	indexKey = regexp.MustCompile(`^/[^[:space:]]+$`)
	anchor   = regexp.MustCompile(`^#[a-zA-Z0-9_-]+$`)
)

func validSource(source, key string) bool {
	switch source {
	case "iam.md":
		return iamKey.MatchString(key)
	case "index.md":
		return indexKey.MatchString(key)
	default:
		return sources[source] != "" && (key == "" || strings.HasPrefix(sources[source], overview) && anchor.MatchString(key))
	}
}

func load(root fs.FS) ([]entry, error) {
	data, err := fs.ReadFile(root, "data/preferred.json")
	if err != nil {
		return nil, err
	}
	names, err := prose.DecodeNames(data)
	if err != nil {
		return nil, err
	}
	data, err = fs.ReadFile(root, "data/aws_sources.csv")
	if err != nil {
		return nil, err
	}
	rows, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 || !slices.Equal(rows[0], []string{"preferred", "checked", "source", "key", "observed", "status"}) {
		return nil, errors.New("invalid AWS source header")
	}
	if len(rows)-1 != len(names.Services) {
		return nil, fmt.Errorf("expected one source per service, got %d for %d services", len(rows)-1, len(names.Services))
	}
	var entries []entry
	for i, row := range rows[1:] {
		name, date, source, key, observed, status := row[0], row[1], row[2], row[3], row[4], row[5]
		if name != names.Services[i] || (i > 0 && name == names.Services[i-1]) {
			return nil, fmt.Errorf("source row %d: expected unique service %q, got %q", i+2, names.Services[i], name)
		}
		if _, err := time.Parse(time.DateOnly, date); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if !validSource(source, key) {
			return nil, fmt.Errorf("%s: invalid source or link key", name)
		}
		want := "match"
		if observed != name {
			want = "different"
		} else if source == "shutdown.md" {
			want = "historical"
		}
		if status != want || observed == "" || !utf8.ValidString(observed) || strings.TrimSpace(observed) != observed {
			return nil, fmt.Errorf("%s: invalid observation or status", name)
		}
		entries = append(entries, entry{name, source, key, observed})
	}
	return entries, nil
}

var (
	link      = regexp.MustCompile(`(?m)^[+-] \[([^\]\n]+)\]\(([^)\n]+)\)`)
	iamPrefix = regexp.MustCompile(` \([a-zA-Z0-9.-]+\)$`)
)

func linkLabels(data []byte, source string) map[string][]string {
	labels := map[string][]string{}
	for _, m := range link.FindAllStringSubmatch(string(data), -1) {
		label := m[1]
		if source == "iam.md" {
			label = iamPrefix.ReplaceAllString(label, "")
		}
		labels[m[2]] = append(labels[m[2]], label)
	}
	return labels
}

func compare(entries []entry, snapshots fs.FS) (string, error) {
	type document struct {
		data   []byte
		labels map[string][]string
	}
	documents := map[string]document{}
	var out strings.Builder
	for _, e := range entries {
		doc, ok := documents[e.source]
		if !ok {
			data, err := fs.ReadFile(snapshots, e.source)
			if err != nil {
				return "", err
			}
			doc = document{data, linkLabels(data, e.source)}
			documents[e.source] = doc
		}
		values := doc.labels[e.key]
		switch {
		case e.source == "gamelift.html":
			if !strings.Contains(string(doc.data), ">"+e.observed+"</h1>") {
				fmt.Fprintf(&out, "missing %q in %s\n", e.observed, e.source)
				continue
			}
		case e.key == "":
			if !regexp.MustCompile(`(^|\W)` + regexp.QuoteMeta(e.observed) + `(\W|$)`).Match(doc.data) {
				fmt.Fprintf(&out, "missing %q in %s\n", e.observed, e.source)
				continue
			}
		case len(values) != 1:
			fmt.Fprintf(&out, "review %q in %s: %d labels for %q\n", e.preferred, e.source, len(values), e.key)
			continue
		case values[0] != e.observed:
			fmt.Fprintf(&out, "changed %q in %s: %q -> %q\n", e.preferred, e.source, e.observed, values[0])
			continue
		}
		if e.observed != e.preferred {
			fmt.Fprintf(&out, "known %q in %s: %q\n", e.preferred, e.source, e.observed)
		}
	}
	return out.String(), nil
}
