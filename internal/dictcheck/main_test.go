package main

import (
	"errors"
	"io"
	"strings"
	"testing"
	"testing/fstest"
)

func archive(names string) fstest.MapFS {
	root := fstest.MapFS{
		"data/format_variants.json":   {Data: []byte(`{"GitHub":["Git Hub"], "ChatGPT":["Chat GPT"]}`)},
		"data/aws_service_names.json": {Data: []byte(`{"Amazon S3":["AWS S3"]}`)},
	}
	if names != "" {
		root["data/preferred.json"] = &fstest.MapFile{Data: []byte(names)}
	}
	return root
}

const current = `{"general":["ChatGPT","GitHub"],"services":["Amazon S3"]}`

func TestReportWriteFailure(t *testing.T) {
	reader, output := io.Pipe()
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	err := run(archive(current), archive(`{"general":[],"services":[]}`), output)
	if !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("expected a closed pipe error, got %v", err)
	}
}

func TestEquivalent(t *testing.T) {
	for _, base := range []string{"", current} {
		report, err := compare(archive(base), archive(`{"services":["Amazon S3"],"general":["GitHub","ChatGPT"]}`))
		if err != nil || report != "" {
			t.Fatalf("base %q: report %q, error %v", base, report, err)
		}
	}
}

func TestChangePreferred(t *testing.T) {
	const want = `- general "GitHub"
+ general "Git Hub"
"GIT HUB": [0:7 "GitHub"] -> [0:7 "Git Hub"]
"GITHUB": [0:6 "GitHub"] -> [0:6 "Git Hub"]
"Git Hub": [0:7 "GitHub"] -> []
"GitHub": [] -> [0:6 "Git Hub"]
"git hub": [0:7 "GitHub"] -> [0:7 "Git Hub"]
"github": [0:6 "GitHub"] -> [0:6 "Git Hub"]
`
	for _, base := range []string{"", current} {
		report, err := compare(archive(base), archive(`{"general":["Git Hub","ChatGPT"],"services":["Amazon S3"]}`))
		if err != nil || report != want {
			t.Fatalf("base %q: report\n%s\nerror %v", base, report, err)
		}
	}
}

func TestNewService(t *testing.T) {
	report, err := compare(archive(current), archive(`{"general":["GitHub","ChatGPT"],"services":["Amazon S3","AWS Widget"]}`))
	if err != nil || !strings.Contains(report, `"Amazon Widget": [] -> [0:13 "AWS Widget"]`) {
		t.Fatalf("report %q, error %v", report, err)
	}
}

func TestCollisions(t *testing.T) {
	base := archive(current)
	for _, names := range []string{
		`{"general":["GitHub","Git Hub","GCP","Google Cloud"],"services":[]}`,
		`{"general":["Google Cloud","GCP","Git Hub","GitHub"],"services":[]}`,
	} {
		_, err := compare(base, archive(names))
		if err == nil || !strings.Contains(err.Error(), `"GitHub" and "Git Hub"`) || !strings.Contains(err.Error(), `"Google Cloud" and "GCP"`) {
			t.Fatalf("expected both conflicts, got %v", err)
		}
	}
}

func TestEmptyGroups(t *testing.T) {
	const empty = `{"services":[],"general":[]}`
	if report, err := compare(archive(empty), archive(empty+"\n")); err != nil || report != "" {
		t.Fatalf("report %q, error %v", report, err)
	}
}

func TestMissingOrInvalidNames(t *testing.T) {
	for _, names := range []string{
		"", `{}`, `{"general":[]}`, `{"general":[],"services":["Widget"]}`,
		`{"general":[],"general":[],"services":[]}`,
		`{"services":[],"serv\u0069ces":[],"general":[]}`,
		`{"General":[],"services":[]}`,
		`{"general":[],"services":[],"servics":[]}`,
		`{"general":[],"services":null}`,
		`{"general":[],"services":[]} {}`,
		`{"general":[""],"services":[]}`,
		`{"general":[" GitHub"],"services":[]}`,
		`{"general":["GitHub "],"services":[]}`,
		`{"general":["Git  Hub"],"services":[]}`,
		`{"general":["Git\tHub"],"services":[]}`,
		`{"general":["Git\u007fHub"],"services":[]}`,
		`{"general":["Café"],"services":[]}`,
		`{"general":[],"services":["AWS  S3"]}`,
	} {
		if _, err := compare(archive(current), archive(names)); err == nil {
			t.Errorf("accepted candidate %q", names)
		}
	}
	if _, err := compare(archive("{"), archive(current)); err == nil {
		t.Fatal("fell back to legacy keys with invalid preferred.json")
	}
}
