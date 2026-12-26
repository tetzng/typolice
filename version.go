package typolice

import (
	"regexp"
	"strings"
	"sync"

	"github.com/tetzng/typolice/internal/prose"
)

var protocolPattern = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`HTTP 2|OAuth2\.0`)
})

func (d *documentChecks) neighbors(start, end int) (string, string) {
	if d.field.HTML {
		return d.html.Around(d.source, start, end)
	}
	return d.source[d.field.Start:start], d.source[end:d.field.End]
}

func checkProtocol(d *documentChecks, span string, offset int) {
	for _, loc := range protocolPattern().FindAllStringIndex(span, -1) {
		start, end := loc[0], loc[1]
		before, after := d.neighbors(offset+start, offset+end)
		if !prose.WordStart(before, len(before)) || !prose.WordEnd(after, 0) {
			continue
		}
		if len(before) > 0 && strings.IndexByte(".+-", before[len(before)-1]) >= 0 {
			continue
		}
		if len(after) > 0 && strings.IndexByte("+-", after[0]) >= 0 {
			continue
		}
		if len(after) > 1 && (after[0] == '.' || after[0] == ',') && after[1] >= '0' && after[1] <= '9' {
			continue
		}
		raw, preferred := span[start:end], "HTTP/2"
		if raw == "OAuth2.0" {
			preferred = "OAuth 2.0"
		}
		if !d.custom[raw] && !d.custom[preferred] {
			d.suggest(RuleProtocol, offset+start, raw, preferred, "protocol notation")
		}
	}
}

var releasePattern = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`(?m)^[ \t]*(?i:release(?: version)?|version):[ \t]*(v[0-9]+\.\.[0-9]+|v [0-9]+\.[0-9]+\.[0-9]+)[ \t]*\r?$`)
})

func checkReleaseVersion(d *documentChecks, span string, offset int) {
	for _, loc := range releasePattern().FindAllStringSubmatchIndex(span, -1) {
		start, end := offset+loc[0], offset+loc[1]
		before, after := d.neighbors(start, end)
		before = strings.TrimRight(before, " \t\r")
		after = strings.TrimLeft(after, " \t\r")
		if before != "" && !strings.HasSuffix(before, "\n") || after != "" && !strings.HasPrefix(after, "\n") {
			continue
		}
		raw := span[loc[2]:loc[3]]
		preferred := strings.Replace(raw, "..", ".", 1)
		preferred = strings.Replace(preferred, " ", "", 1)
		if !d.custom[raw] && !d.custom[preferred] {
			d.suggest(RuleReleaseVersion, offset+loc[2], raw, preferred, "release version notation")
		}
	}
}
