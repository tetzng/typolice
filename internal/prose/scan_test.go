package prose_test

import (
	"encoding/json"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/tetzng/typolice/internal/prose"
)

func fixture(t testing.TB, file string, target any) {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("../.."), file)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, target); err != nil {
		t.Fatal(err)
	}
}

func dictionaries(t testing.TB) (general, services map[string][]string) {
	t.Helper()
	fixture(t, "data/format_variants.json", &general)
	fixture(t, "data/aws_service_names.json", &services)
	return general, services
}

func preferred(t testing.TB) prose.Names {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("../.."), "data/preferred.json")
	if err != nil {
		t.Fatal(err)
	}
	names, err := prose.DecodeNames(data)
	if err != nil {
		t.Fatal(err)
	}
	return names
}

func matcher(t testing.TB) *prose.Matcher {
	t.Helper()
	m, err := prose.New(preferred(t))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestDictionary(t *testing.T) {
	general, services := dictionaries(t)
	m := matcher(t)
	var canonical, aliases int
	for _, dict := range []map[string][]string{general, services} {
		for name, legacy := range dict {
			if name == "Amazon WorkSpaces Secure Browse" {
				name = "Amazon WorkSpaces Secure Browser"
			}
			if got := m.Scan(name); len(got) != 0 {
				t.Errorf("canonical %q reported %v", name, got)
			}
			canonical++
			for _, spelling := range legacy {
				checkFull(t, m, spelling, name)
				aliases++
			}
		}
	}
	if canonical != 268 || aliases != 1123 {
		t.Fatalf("got %d canonical names, %d legacy aliases", canonical, aliases)
	}
}

func checkFull(t testing.TB, m *prose.Matcher, input, preferred string) {
	t.Helper()
	want := prose.Match{Start: 0, End: len(input), Preferred: preferred}
	if got := m.Scan(input); len(got) != 1 || got[0] != want {
		t.Errorf("%q got %v want [%v]", input, got, want)
	}
}

func TestNewForms(t *testing.T) {
	m := matcher(t)
	for input, preferred := range map[string]string{
		"cHaTgPt":                              "ChatGPT",
		"GiT \u3000 \u00a0hUb":                 "GitHub",
		"vScOdE":                               "VS Code",
		"eLaStIc   SeArCh":                     "Elasticsearch",
		"amazonAPP 2 cONTAINER":                "AWS App2Container",
		"AWS Q Developer in chat applications": "Amazon Q Developer in chat applications",
		"AWS EC2 Auto Scaling":                 "Amazon EC2 Auto Scaling",
		"AWS QuickSight":                       "Amazon QuickSight",
		"awsElasti cache":                      "Amazon ElastiCache",
		"amazon x RAY":                         "AWS X-Ray",
		"nUxt.js":                              "Nuxt",
		"NoDejS":                               "Node.js",
		"Chat" + strings.Repeat(" ", 65536) + "gpt": "ChatGPT",
	} {
		checkFull(t, m, input, preferred)
	}
}

func TestExcluded(t *testing.T) {
	m := matcher(t)
	for _, input := range []string{
		"C hatG PT", "Chat G P T", "VS Co de", "G C P", "gcp", "Google Cloud platform", "Google Cloud  Platform",
		"Chat\tGPT", "Git\nHub", "Git\r\nHub", "Chat\u200bGPT", "Chat\u2009GPT", "ＧｉｔＨｕｂ",
		"Github2", "1Github", "x_Github", "Github_", "myGithubClient", "GithubActions", "AWS S3bucket",
		"AWS Example Service", "Amazon query", "AWS Quiz", "AWS S 3", "AWS Elasti c Block Store",
		"AWS AppStream 20", "AWS AppStream 2.00", "NodeXjs", "Node-js", "AWS X/Ray", "Git\xffHub", "\xc2", "Chat\xe3\x80",
	} {
		if got := m.Scan(input); len(got) != 0 {
			t.Errorf("%q got %v", input, got)
		}
	}
}

func TestByteRanges(t *testing.T) {
	text := "\xffでGit　Hub、GitHubとGit　Hub\xff"
	want := []prose.Match{
		{Start: 4, End: 13, Preferred: "GitHub"},
		{Start: 25, End: 34, Preferred: "GitHub"},
	}
	if got := matcher(t).Scan(text); !slices.Equal(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
}

func TestPreferredKeysOnly(t *testing.T) {
	m, err := prose.New(prose.Names{General: []string{"CODE", "Code Review", "REVIEW"}})
	if err != nil {
		t.Fatal(err)
	}
	checkFull(t, m, "code review", "Code Review")
	if got := m.Scan("Code Review ignored"); len(got) != 0 {
		t.Errorf("unexpected corrections %v", got)
	}
	if _, err := prose.New(prose.Names{General: []string{"US", "us"}}); err == nil {
		t.Error("ambiguous preferred keys accepted")
	}
}

func FuzzScan(f *testing.F) {
	m := matcher(f).WithOverlays(map[string][]string{"Local": {"猫", "Hub", "GitHub", "GitHub CLI", "GPT"}})
	f.Add("Chat GPT、Git　Hub")
	f.Add("AWS S\xff3\xc2")
	f.Add("Nuxt.js GitHub github 猫 GitHub CLI")
	f.Fuzz(func(t *testing.T, input string) {
		end := 0
		for _, hit := range m.Scan(input) {
			if hit.Start < end || hit.Start >= hit.End || hit.End > len(input) || input[hit.Start:hit.End] == hit.Preferred {
				t.Fatalf("invalid correction %v", hit)
			}
			end = hit.End
		}
	})
}

func TestNameBoundaries(t *testing.T) {
	m, err := prose.New(prose.Names{General: []string{"C++", ".NET", "Foo Bar", "BAR"}})
	if err != nil {
		t.Fatal(err)
	}
	for spelling, name := range map[string]string{"c++": "C++", ".net": ".NET", "foo bar": "Foo Bar"} {
		checkFull(t, m, spelling, name)
	}
	for _, text := range []string{"x.net", "c++11", "Foo Bar", "Éfoobar", "foobará", "Ａfoobar", "foobar５", "foobar\u0301"} {
		if got := m.Scan(text); len(got) != 0 {
			t.Errorf("unexpected match in %q: %v", text, got)
		}
	}
	if _, err := prose.New(prose.Names{General: []string{"Foo Bar", "FooBar"}}); err == nil {
		t.Fatal("space collision accepted")
	}
}

func TestServicePrefixes(t *testing.T) {
	services := preferred(t).Services
	m, err := prose.New(prose.Names{Services: services})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range services {
		prefix, suffix, _ := strings.Cut(name, " ")
		other := "AWS"
		if prefix == "AWS" {
			other = "Amazon"
		}
		checkFull(t, m, other+" "+suffix, name)
	}
}

func TestSplitPositions(t *testing.T) {
	m := matcher(t)
	for _, marked := range []string{"Chat GPT", "Git Hub", "Cloud flare", "Fire store", "Elastic search", "Amazon Key spaces", "AWS App 2 Container", "AWS S3"} {
		var allowed []int
		key := ""
		for _, part := range strings.Fields(marked) {
			allowed = append(allowed, len(key))
			key += strings.ToLower(part)
		}
		for i := 1; i < len(key); i++ {
			input := key[:i] + " " + key[i:]
			want := slices.Contains(allowed, i)
			got := m.Scan(input)
			full := len(got) == 1 && got[0].Start == 0 && got[0].End == len(input)
			if full != want {
				t.Errorf("full match for %q = %t, want %t", input, full, want)
			}
		}
	}
}

func TestMarksAtNameBoundaries(t *testing.T) {
	m := matcher(t)
	for _, prefix := range []string{"が", "か\u3099", "カ\u3099\ufe00", "葛\U000E0100"} {
		text := prefix + "Github"
		want := prose.Match{Start: len(prefix), End: len(text), Preferred: "GitHub"}
		if got := m.Scan(text); len(got) != 1 || got[0] != want {
			t.Errorf("%q got %v want [%v]", text, got, want)
		}
	}
	for _, text := range []string{"e\u0301Github", "\u3099Github", " \u3099Github", "Github\u3099"} {
		if got := m.Scan(text); len(got) != 0 {
			t.Errorf("unexpected match in %q: %v", text, got)
		}
	}
}
