package networkmedia

import (
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ygelfand/libcountertop/pkg/media/smburl"
)

// Keep identity on the existing media metadata path, shared by the player UI.
// Connection details and arbitrary metadata (including artwork URLs) must never
// cross that boundary. No extra network probe or media download is needed.
func videoTitle(raw, metadata string, source saved) string {
	if title := safeVideoTitle(metadata, source); title != "" &&
		!strings.EqualFold(title, "Video") && !strings.EqualFold(title, "Network video") {
		return title
	}
	relative, err := smburl.Parse(raw)
	if err != nil {
		return "Video"
	}
	if title := safeVideoTitle(path.Base(relative), source); title != "" {
		return title
	}
	return "Video"
}

func safeVideoTitle(value string, source saved) string {
	// A title is plain display text, not a path, URL, query, credential or control
	// sequence. Reject rather than partially redact ambiguous metadata. Validate
	// the entire value before truncating so a long prefix cannot hide unsafe data.
	if !utf8.ValidString(value) || strings.ContainsAny(value, "/\\:@?&#=%") {
		return ""
	}
	for _, r := range value {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ""
		}
	}
	value = strings.Join(strings.Fields(value), " ")
	lower := strings.ToLower(value)
	for _, private := range []string{source.Host, source.Share, source.Username, source.Domain, source.Password} {
		if private != "" && strings.Contains(lower, strings.ToLower(private)) {
			return ""
		}
	}
	const maxRunes = 160
	runes := []rune(value)
	if len(runes) > maxRunes {
		return string(runes[:maxRunes-1]) + "…"
	}
	return value
}
