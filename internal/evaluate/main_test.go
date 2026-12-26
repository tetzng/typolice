package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestScores(t *testing.T) {
	const input = `{"id":"1","category":"prose","text":"猫 Github","expected":[{"start":4,"end":10,"typo":"Github","preferred":"GitHub"},{"start":4,"end":10,"typo":"Github","preferred":"GitHub"}]}
{"id":"2","category":"go","format":"go","text":"// Github\npackage p\nconst x = \"Github\"","expected":[{"start":3,"end":9,"typo":"Github","preferred":"GitHub"}]}
{"id":"3","category":"prose","text":"Github","expected":[{"start":0,"end":6,"typo":"Github","preferred":"Other"}]}
{"id":"4","category":"prose","text":"\u0060Github\u0060 Github","expected":[{"start":1,"end":7,"typo":"Github","preferred":"GitHub"}]}
{"id":"5","category":"extra","text":"Github","expected":[]}
{"id":"6","category":"clean","text":"GitHub","expected":[]}
{"id":"7","category":"miss","text":"teh","expected":[{"start":0,"end":3,"typo":"teh","preferred":"the"}]}`
	const want = `{"total":{"examples":7,"tp":2,"fp":3,"fn":4,"precision":0.4,"recall":0.3333333333333333},"categories":{` +
		`"clean":{"examples":1,"tp":0,"fp":0,"fn":0,"precision":null,"recall":null},` +
		`"extra":{"examples":1,"tp":0,"fp":1,"fn":0,"precision":0,"recall":null},` +
		`"go":{"examples":1,"tp":1,"fp":0,"fn":0,"precision":1,"recall":1},` +
		`"miss":{"examples":1,"tp":0,"fp":0,"fn":1,"precision":null,"recall":0},` +
		`"prose":{"examples":3,"tp":1,"fp":2,"fn":3,"precision":0.3333333333333333,"recall":0.25}}}` + "\n"
	var out strings.Builder
	if err := run(strings.NewReader(input), &out, options{}); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != want {
		t.Errorf("got %s want %s", got, want)
	}
}

func TestDetailsAndOptionalChecks(t *testing.T) {
	const input = `{"id":"usage","category":"docs","text":"GtiHub ギットハブ","jaUsage":{"GitHub":["ギットハブ"]},"expected":[{"start":0,"end":6,"typo":"GtiHub","preferred":"GitHub"},{"start":7,"end":22,"typo":"ギットハブ","preferred":"GitHub"}]}
{"id":"plain","category":"docs","text":"ギットハブ","expected":[]}
{"id":"go","category":"code","format":"go","text":"// GtiHub ギットハブ\npackage p\nconst x = \"GtiHub ギットハブ\"","jaUsage":{"GitHub":["ギットハブ"]},"expected":[{"start":3,"end":9,"typo":"GtiHub","preferred":"GitHub"}]}
{"id":"near","category":"docs","text":"GtiHub","expected":[{"start":0,"end":6,"typo":"GtiHub","preferred":"GitHub"}]}`
	for _, tc := range []struct {
		near bool
		want string
	}{
		{false, `{"go":{"tp":0,"fp":1,"fn":1},"near":{"tp":0,"fp":0,"fn":1},"plain":{"tp":0,"fp":0,"fn":0},"usage":{"tp":1,"fp":0,"fn":1}}`},
		{true, `{"go":{"tp":1,"fp":1,"fn":0},"near":{"tp":1,"fp":0,"fn":0},"plain":{"tp":0,"fp":0,"fn":0},"usage":{"tp":2,"fp":0,"fn":0}}`},
	} {
		var out strings.Builder
		if err := run(strings.NewReader(input), &out, options{details: true, nearSpelling: tc.near}); err != nil {
			t.Fatal(err)
		}
		var report struct{ Examples json.RawMessage }
		if err := json.Unmarshal([]byte(out.String()), &report); err != nil {
			t.Fatal(err)
		}
		if string(report.Examples) != tc.want {
			t.Errorf("near-spelling=%t: got %s, want %s", tc.near, report.Examples, tc.want)
		}
	}
}

func TestDeveloperGlossary(t *testing.T) {
	const row = `{"id":"glossary","category":"test","text":"Postgresql","expected":[{"start":0,"end":10,"typo":"Postgresql","preferred":"PostgreSQL"}]}`
	for _, enabled := range []bool{false, true} {
		var buf strings.Builder
		if err := run(strings.NewReader(row), &buf, options{developer: enabled}); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(buf.String(), `"tp":1`) != enabled {
			t.Errorf("developer=%t: %s", enabled, buf.String())
		}
	}
}

func TestRejectsInvalidInputWithoutEchoingData(t *testing.T) {
	const valid = `{"id":"private-id","category":"private-category","text":"private-text","expected":[]}`
	withUsage := func(value string) string {
		return strings.Replace(valid, "{", `{"jaUsage":`+value+",", 1)
	}
	for name, input := range map[string]string{
		"duplicate jaUsage": withUsage(`{"private":["語"]},"jaUsage":{"private":["別"]}`),
		"null usage":        withUsage("null"),
		"empty usage":       withUsage("{}"),
		"repeated spelling": withUsage(`{"private":["語"],"pri\u0076ate":["別"]}`),
		"duplicate alias":   withUsage(`{"private":["語","語"]}`),
		"malformed aliases": withUsage(`{"private":{"語":[]}}`),
		"non-Japanese":      withUsage(`{"private":["plain"]}`),
		"cycle":             withUsage(`{"甲":["乙"],"乙":["甲"]}`),
		"duplicate start":   strings.Replace(valid, "[]", `[{"start":0,"start":0,"end":7,"typo":"private","preferred":"x"}]`, 1),
		"empty":             "",
		"blank line":        valid + "\n\n",
		"two objects":       valid + valid,
		"duplicate id":      valid + "\n" + valid,
		"duplicate key":     strings.Replace(valid, `"expected"`, `"expected":[],"expected"`, 1),
		"unknown field":     strings.Replace(valid, "expected", "private-field", 1),
		"empty id":          strings.Replace(valid, "private-id", " ", 1),
		"missing category":  strings.Replace(valid, `"category":"private-category",`, "", 1),
		"empty text":        strings.Replace(valid, "private-text", "", 1),
		"invalid utf8":      strings.Replace(valid, "private-text", "private-\xff", 1),
		"missing labels":    strings.Replace(valid, `,"expected":[]`, "", 1),
		"null labels":       strings.Replace(valid, "[]", "null", 1),
		"invalid format":    strings.Replace(valid, "{", `{"format":"private-format",`, 1),
		"invalid Go":        strings.Replace(valid, "{", `{"format":"go",`, 1),
		"missing start":     strings.Replace(valid, "[]", `[{"end":7,"typo":"private","preferred":"x"}]`, 1),
		"invalid range":     strings.Replace(valid, "[]", `[{"start":-1,"end":7,"typo":"private","preferred":"x"}]`, 1),
		"mismatched typo":   strings.Replace(valid, "[]", `[{"start":0,"end":6,"typo":"private","preferred":"x"}]`, 1),
		"missing preferred": strings.Replace(valid, "[]", `[{"start":0,"end":7,"typo":"private"}]`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			var out strings.Builder
			err := run(strings.NewReader(input), &out, options{details: true})
			if err == nil || strings.Contains(err.Error(), "private") || out.Len() != 0 {
				t.Errorf("got error %v, output %q", err, out.String())
			}
		})
	}
}

func TestLineComments(t *testing.T) {
	const input = `{"id":"1","category":"fragment","format":"line-comments","text":"    x, // Typescript","expected":[{"start":10,"end":20,"typo":"Typescript","preferred":"TypeScript"}]}`
	var out strings.Builder
	if err := run(strings.NewReader(input), &out, options{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"tp":1,"fp":0,"fn":0`) {
		t.Fatalf("unexpected scores: %s", out.String())
	}
}
