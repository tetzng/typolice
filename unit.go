package typolice

import (
	"regexp"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

var unitPattern = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`([0-9]+) ?(MB|Mb|ms|MS)`)
})

var unitLabel = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`(?i)^ \((megabytes?|megabits?|milliseconds?|megasiemens)\)`)
})

func unitCheck(id RuleID) func(*documentChecks, string, int) {
	return func(d *documentChecks, span string, offset int) {
		for line := range strings.SplitAfterSeq(span, "\n") {
			matches := unitPattern().FindAllStringSubmatchIndex(line, -1)
			if len(matches) > 0 && !d.unitCommand(line, offset) {
				for _, loc := range matches {
					d.checkUnit(id, line, offset, loc)
				}
			}
			offset += len(line)
		}
	}
}

func (d *documentChecks) unitCommand(line string, offset int) bool {
	before, _ := d.field.Around(d.source, &d.html, offset, offset+len(line))
	before = before[strings.LastIndexByte(before, '\n')+1:]
	first := strings.TrimLeft(before, " \t")
	if first == "" {
		first = strings.TrimLeft(line, " \t")
	}
	cmd := first
	if end := strings.IndexAny(first, " \t"); end >= 0 {
		cmd = first[:end]
	}
	switch cmd {
	case "echo", "sleep", "printf", "#", ">":
		return true
	}
	return strings.ContainsAny(line, "=:$%{}|") || strings.Contains(line, "--") ||
		strings.ContainsAny(before, "=:$%{}|") || strings.Contains(before, "--")
}

func (d *documentChecks) checkUnit(id RuleID, line string, offset int, loc []int) {
	start, end := loc[0], loc[5]
	// An inline element can split a decimal, an identifier or a unit label.
	before, after := d.field.Around(d.source, &d.html, offset+start, offset+end)
	number, symbol := line[start:loc[3]], line[loc[4]:end]
	if len(number) > 1 && number[0] == '0' || !standaloneQuantity(before, after) {
		return
	}
	raw := line[start:end]
	var written string
	if label := unitLabel().FindStringSubmatch(after); label != nil {
		written = strings.ToLower(label[1])
	}
	preferred, reason := "", "unit spacing"
	corrected := unitConflict(symbol, written)
	switch {
	case corrected != "":
		if id != RuleUnitCase {
			return
		}
		preferred = line[start:loc[4]] + corrected
		reason = "verify the symbol against the written unit"
	case symbol == "MS" && written == "":
		return
	case id == RuleUnitSpace && loc[3] == loc[4]:
		preferred = number + " " + symbol
	case id == RuleUnitCompact && loc[3] != loc[4]:
		preferred = number + symbol
	}
	if preferred != "" && !d.custom[raw] && !d.custom[preferred] {
		d.suggest(id, offset+start, raw, preferred, reason)
	}
}

// A space can separate a sign or a digit group from the rest of the number.
func continuesNumber(before string) bool {
	prefix := strings.TrimRightFunc(before, func(r rune) bool {
		return r == '\t' || unicode.Is(unicode.Zs, r) || unicode.Is(unicode.Variation_Selector, r)
	})
	last, _ := utf8.DecodeLastRuneInString(prefix)
	return unicode.IsDigit(last) || unicode.Is(unicode.Sm, last) || unicode.Is(unicode.Dash, last) || strings.ContainsRune("˖˗➕➖", last)
}

func standaloneQuantity(before, after string) bool {
	if len(before) > 0 && strings.IndexByte(" \t(\n", before[len(before)-1]) < 0 {
		return false
	}
	if continuesNumber(before) {
		return false
	}
	if len(after) == 0 || strings.IndexByte(" \t\r\n)", after[0]) >= 0 {
		return true
	}
	return strings.IndexByte(".,!?;", after[0]) >= 0 && (len(after) == 1 || strings.IndexByte(" \t\r\n", after[1]) >= 0)
}

func unitConflict(symbol, written string) string {
	switch {
	case symbol == "MB" && (written == "megabit" || written == "megabits"):
		return "Mb"
	case symbol == "Mb" && (written == "megabyte" || written == "megabytes"):
		return "MB"
	case symbol == "MS" && (written == "millisecond" || written == "milliseconds"):
		return "ms"
	case symbol == "ms" && written == "megasiemens":
		return "MS"
	}
	return ""
}
