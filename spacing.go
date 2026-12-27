package typolice

import (
	"regexp"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/tetzng/typolice/internal/prose"
)

func japaneseSpacing(id RuleID) func(*documentChecks, string, int) {
	return func(d *documentChecks, span string, offset int) {
		for end := 0; end < len(span); {
			if !isEnglishLetter(span[end]) {
				end++
				continue
			}
			start := end
			for end < len(span) && isEnglishLetter(span[end]) {
				end++
			}
			lettersEnd := end
			for end < len(span) && (isEnglishLetter(span[end]) || span[end] >= '0' && span[end] <= '9' ||
				span[end] == '.' && !prose.WordEnd(span, end+1)) {
				end++
			}
			if end != lettersEnd && !d.technicalSpacingName(span[start:end], offset+start) {
				continue
			}
			if !prose.WordStart(span, start) || !prose.WordEnd(span, end) {
				continue
			}
			if start > 0 && strings.IndexByte(".+-", span[start-1]) >= 0 ||
				end < len(span) && strings.IndexByte("+-", span[end]) >= 0 {
				continue
			}
			left, right := start, end
			preferred := span[start:end]
			if id == RuleJACompact {
				if start > 0 && span[start-1] == ' ' && endsJapanese(span[:start-1]) {
					left--
				}
				if end < len(span) && span[end] == ' ' && startsJapanese(span[end+1:]) {
					right++
				}
			} else {
				if endsJapanese(span[:start]) {
					preferred = " " + preferred
				}
				if startsJapanese(span[end:]) {
					preferred += " "
				}
			}
			raw := span[left:right]
			if raw != preferred {
				d.suggestSpacing(id, offset+left, raw, preferred, "Japanese and Latin word spacing")
			}
		}
	}
}

// Accept only known names here. Arbitrary digits and dots can be versions or filenames.
func (d *documentChecks) technicalSpacingName(name string, start int) bool {
	switch name {
	case "HTML5", "CSS3", "IPv4", "IPv6", "S3", "EC2", "Node.js", "Next.js", "Vue.js":
	default:
		return false
	}
	before, after := d.field.Around(d.source, &d.html, start, start+len(name))
	prev, _ := utf8.DecodeLastRuneInString(before)
	next, _ := utf8.DecodeRuneInString(after)
	const punctuation = "「」『』（）【】〈〉《》［］〔〕、。！？：；，．…‥・“”‘’"
	if before != "" && !japanese(prev) && !unicode.IsSpace(prev) && !strings.ContainsRune(punctuation+"([", prev) {
		return false
	}
	// Distinguish sentence endings from query strings and file extensions.
	if strings.ContainsRune(".,!?;:", next) {
		r, _ := utf8.DecodeRuneInString(after[1:])
		return len(after) == 1 || unicode.IsSpace(r) || strings.ContainsRune(punctuation+")]!?", r)
	}
	return after == "" || japanese(next) || unicode.IsSpace(next) || strings.ContainsRune(punctuation+")]", next)
}

func startsJapanese(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return japanese(r)
}

func endsJapanese(s string) bool {
	r, _ := utf8.DecodeLastRuneInString(s)
	return japanese(r)
}

func japanese(r rune) bool {
	return unicode.In(r, unicode.Hiragana, unicode.Katakana, unicode.Han) || r == 'ー'
}

var punctuationPattern = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`[「『（【〈《] +| +[」』）】〉》、。！？]`)
})

func checkJapanesePunctuation(d *documentChecks, span string, offset int) {
	for _, loc := range punctuationPattern().FindAllStringIndex(span, -1) {
		start, end := loc[0], loc[1]
		raw := span[start:end]
		if raw[0] == ' ' {
			before, _ := d.field.Around(d.source, &d.html, offset+start, offset+end)
			prev, _ := utf8.DecodeLastRuneInString(before)
			if start == 0 || unicode.IsSpace(prev) {
				continue
			}
		} else {
			next, _ := utf8.DecodeRuneInString(span[end:])
			if end == len(span) || unicode.IsSpace(next) || strings.ContainsRune("」』）】〉》", next) {
				continue
			}
		}
		d.suggestSpacing(RuleJAPunctuation, offset+start, raw, strings.Trim(raw, " "), "Japanese punctuation spacing")
	}
}

var counterPattern = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`([0-9]+) ?[件個人本枚台回]`)
})

func counterSpacing(id RuleID) func(*documentChecks, string, int) {
	return func(d *documentChecks, span string, offset int) {
		for _, loc := range counterPattern().FindAllStringSubmatchIndex(span, -1) {
			start, end := loc[0], loc[1]
			before, _ := d.field.Around(d.source, &d.html, offset+start, offset+end)
			prev, _ := utf8.DecodeLastRuneInString(before)
			if before != "" && !japanese(prev) && !unicode.IsSpace(prev) && !strings.ContainsRune("「『（【〈《、。！？(［[:：", prev) {
				continue
			}
			prefix := strings.TrimRight(before, " \t:：")
			if continuesNumber(prefix) {
				continue
			}
			number := span[start:loc[3]]
			if len(number) > 1 && number[0] == '0' {
				continue
			}
			raw := span[start:end]
			var preferred string
			switch {
			case id == RuleCounterSpace && span[loc[3]] != ' ':
				preferred = number + " " + span[loc[3]:end]
			case id == RuleCounterCompact && span[loc[3]] == ' ':
				preferred = number + span[loc[3]+1:end]
			default:
				continue
			}
			d.suggestSpacing(id, offset+start, raw, preferred, "Japanese counter spacing")
		}
	}
}

func (d *documentChecks) suggestSpacing(id RuleID, start int, raw, preferred, reason string) {
	if len(d.custom) != 0 {
		before, after := d.field.Around(d.source, &d.html, start, start+len(raw))
		if d.prose.WouldMatchAlias(before, preferred, after) {
			return
		}
	}
	d.suggest(id, start, raw, preferred, reason)
}
