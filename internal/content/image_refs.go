package content

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Keep the image allowlist in step with markdownBlocks and inlineParts in content.mjs.
const markdownSpace = `[\t-\r\p{Z}\x{FEFF}]`

var (
	fenceMarker = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})([^\r\u2028\u2029]*)")
	atxHeading  = regexp.MustCompile(`^ {0,3}#{1,6}` + markdownSpace + `+([^\r\x{2028}\x{2029}]+)`)
	inlineToken = regexp.MustCompile("`[^`]+`|" +
		`!\[\[([^\]|]+)(?:\|[^\]]*)?\]\]|` +
		`!\[[^\]]*\]\(` + markdownSpace + `*(?:<([^>]+)>|([^()]+?))` + markdownSpace + `*\)|\*\*[^*]+\*\*`)
)

func markdownTrim(s string) string {
	// JavaScript trim includes BOM and excludes NEXT LINE.
	return strings.TrimFunc(s, func(r rune) bool { return r == '\ufeff' || (r != '\u0085' && unicode.IsSpace(r)) })
}

func withoutFrontmatter(source string) string {
	source = strings.TrimPrefix(source, "\ufeff")
	first, rest, _ := strings.Cut(source, "\n")
	if markdownTrim(first) == "---" {
		for rest != "" {
			var line string
			line, rest, _ = strings.Cut(rest, "\n")
			if end := markdownTrim(line); end == "---" || end == "..." {
				return rest
			}
		}
	}
	return source
}

func referencesImage(source, ref string) bool {
	var fence string
	for line := range strings.SplitSeq(withoutFrontmatter(source), "\n") {
		if marker := fenceMarker.FindStringSubmatch(line); marker != nil {
			if fence == "" {
				fence = marker[1]
			} else if strings.HasPrefix(marker[1], fence) && markdownTrim(marker[2]) == "" {
				fence = ""
			}
			continue
		}
		if fence != "" || !strings.Contains(line, "![") {
			continue
		}
		if heading := atxHeading.FindStringSubmatch(line); heading != nil {
			line = heading[1]
		}
		for {
			match := inlineToken.FindStringSubmatchIndex(line)
			if match == nil {
				break
			}
			// Only image tokens capture a destination. Code and bold text stay literal.
			for i := 2; i < len(match); i += 2 {
				if match[i] < 0 {
					continue
				}
				dest := markdownTrim(line[match[i]:match[i+1]])
				if decoded, err := url.PathUnescape(dest); err == nil && utf8.ValidString(decoded) {
					dest = decoded
				}
				if dest == ref {
					return true
				}
			}
			line = line[match[1]:]
		}
	}
	return false
}
