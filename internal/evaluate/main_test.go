package main

import (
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
	if err := run(strings.NewReader(input), &out); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != want {
		t.Errorf("got %s want %s", got, want)
	}
}

func TestRejectsInvalidInputWithoutEchoingData(t *testing.T) {
	const valid = `{"id":"private-id","category":"private-category","text":"private-text","expected":[]}`
	for name, input := range map[string]string{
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
			err := run(strings.NewReader(input), &out)
			if err == nil || strings.Contains(err.Error(), "private") || out.Len() != 0 {
				t.Errorf("got error %v, output %q", err, out.String())
			}
		})
	}
}
