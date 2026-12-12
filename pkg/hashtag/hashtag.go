package hashtag

import (
	"strings"
	"unicode"
)

// maxLength is the longest tag accepted, counted in runes.
const maxLength = 100

// Extract returns the distinct hashtags in caption, lowercased, in first-seen
// order. Invalid candidates are ignored rather than reported.
func Extract(caption string) []string {
	var tags []string
	seen := make(map[string]struct{})

	for _, candidate := range candidates(caption) {
		tag, ok := Normalize(candidate)
		if !ok {
			continue
		}
		if _, exists := seen[tag]; exists {
			continue
		}
		seen[tag] = struct{}{}
		tags = append(tags, tag)
	}

	return tags
}

func candidates(caption string) []string {
	var out []string
	runes := []rune(caption)

	for i := 0; i < len(runes); i++ {
		if runes[i] != '#' {
			continue
		}

		start := i + 1
		end := start
		for end < len(runes) && isTagRune(runes[end]) {
			end++
		}

		out = append(out, string(runes[start:end]))
		i = end - 1
	}

	return out
}

func isTagRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)
}

func Normalize(candidate string) (string, bool) {
	candidate = strings.TrimPrefix(candidate, "#")
	if candidate == "" {
		return "", false
	}

	tag := strings.ToLower(candidate)
	runes := []rune(tag)
	if len(runes) > maxLength {
		return "", false
	}

	first := runes[0]
	if first != '_' && !unicode.IsLetter(first) {
		return "", false
	}

	return tag, true
}
