package typolice

import (
	"regexp"
	"strings"

	"golang.org/x/text/unicode/norm"
)

const katakanaPart = `[ァ-ヺｦ-ﾝ][ァ-ヺーヽヾｦ-ﾟ\x{3099}\x{309A}]*`

var katakanaWord = regexp.MustCompile(katakanaPart + `(?:[・･]` + katakanaPart + `)*`)

func checkKatakana(d *documentChecks, span string, offset int) {
	if d.rules != nil && d.rules.levels[RuleKatakana] == "off" {
		return
	}
	for pos := 0; pos < len(span); {
		loc := katakanaWord.FindStringIndex(span[pos:])
		if loc == nil {
			break
		}
		i, j := pos+loc[0], pos+loc[1]
		pos = j
		raw := span[i:j]
		if d.katakanaNames[raw] || d.custom[d.aliasKey(raw)] {
			continue
		}
		// Normalize only the comparison key. Halfwidth voiced marks still
		// occupy their own bytes in the original spelling.
		key := strings.ReplaceAll(norm.NFKC.String(raw), "・", "")
		key = strings.TrimSuffix(key, "ー")
		at := termRange{d.message.Original(offset + i), d.message.Original(offset + j)}
		d.recordTerm(termKey{RuleKatakana, key}, raw, at)
	}
}
