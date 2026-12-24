package dictionary

import (
	"reflect"
	"strings"
	"testing"
)

func TestDecodePreservesSpellingAndSpaces(t *testing.T) {
	got, err := Decode([]byte(" \n" + `{"東京":["東 京"," 東京 "],"a":["A","\ufffd"]}` + "\t\r\n"))
	want := map[string][]string{"東京": {"東 京", " 東京 "}, "a": {"A", "\ufffd"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Decode returned %v, %v", got, err)
	}
}

func TestDecodeRejectsInvalidDictionaries(t *testing.T) {
	for _, tc := range []struct{ name, data, want string }{
		{"empty", "", "byte 1: expected a JSON object"},
		{"null", " \nnull", "byte 3: expected a JSON object"},
		{"array", "[]", "expected a JSON object"},
		{"missing brace", `{"a":["b"]`, "byte 11: expected a preferred form or end of object"},
		{"trailing comma", `{"a":["b"],}`, "expected a preferred form or end of object"},
		{"second object", "{} {}", "byte 4: trailing data"},
		{"trailing garbage", "{}private", "byte 3: trailing data"},
		{"non-JSON whitespace", "{}\u00a0", "byte 3: trailing data"},
		{"invalid UTF-8", "{\"a\":[\"\xff\"]}", "byte 8: invalid UTF-8"},
		{"empty key", `{"":["a"]}`, "entry 1: expected a nonblank preferred form"},
		{"blank key", `{" \u3000":["a"]}`, "entry 1: expected a nonblank preferred form"},
		{"duplicate key", `{"a":["b"],"a":["c"]}`, "entry 2: duplicate preferred form"},
		{"null array", `{"a":null}`, "entry 1: expected a nonempty array"},
		{"empty array", `{"a":[]}`, "entry 1: expected a nonempty array"},
		{"wrong type", `{"a":[1]}`, "entry 1: expected a nonempty array of strings"},
		{"malformed value", `{"a":private}`, "entry 1: expected a nonempty array"},
		{"null alias", `{"a":["b",null]}`, "entry 1, alias 2: expected a nonblank string"},
		{"empty alias", `{"a":[""]}`, "entry 1, alias 1: expected a nonblank string"},
		{"blank alias", `{"a":["\t "]}`, "entry 1, alias 1: expected a nonblank string"},
		{"self-reference", `{"a":["\u0061"]}`, "entry 1, alias 1: alias matches its preferred form"},
		{"duplicate alias", `{"a":["b","\u0062"]}`, "entry 1, alias 2: duplicate alias"},
		{"conflict", `{"a":["private"],"b":["c","private"]}`, "entry 2, alias 2: alias conflicts with entry 1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Decode([]byte(tc.data))
			if got != nil || err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "private") {
				t.Fatalf("got %v, %v, want only an error containing %q", got, err, tc.want)
			}
		})
	}
}
