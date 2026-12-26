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

func checkProtocol(d *documentChecks, span string, offset int) {
	for _, loc := range protocolPattern().FindAllStringIndex(span, -1) {
		start, end := loc[0], loc[1]
		if !prose.WordStart(span, start) || !prose.WordEnd(span, end) {
			continue
		}
		if start > 0 && strings.IndexByte(".+-", span[start-1]) >= 0 {
			continue
		}
		if end < len(span) && strings.IndexByte("+-", span[end]) >= 0 {
			continue
		}
		if end+1 < len(span) && (span[end] == '.' || span[end] == ',') && span[end+1] >= '0' && span[end+1] <= '9' {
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
		if start > d.field.Start && d.source[start-1] != '\n' || end < d.field.End && d.source[end] != '\n' {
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
