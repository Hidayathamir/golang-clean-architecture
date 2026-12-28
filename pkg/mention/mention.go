package mention

import (
	"strings"
	"unicode"
)

const maxLength = 100

// Extract returns the distinct mentioned usernames in text, lowercased, in
// first-seen order.
func Extract(text string) []string {
	var usernames []string
	seen := make(map[string]struct{})

	for _, candidate := range candidates(text) {
		username, ok := Normalize(candidate)
		if !ok {
			continue
		}
		if _, exists := seen[username]; exists {
			continue
		}
		seen[username] = struct{}{}
		usernames = append(usernames, username)
	}

	return usernames
}

func candidates(text string) []string {
	var out []string
	runes := []rune(text)

	for i := 0; i < len(runes); i++ {
		if runes[i] != '@' {
			continue
		}
		if i > 0 && isHandleRune(runes[i-1]) {
			continue
		}

		start := i + 1
		end := start
		for end < len(runes) && isHandleRune(runes[end]) {
			end++
		}

		out = append(out, string(runes[start:end]))
		i = end - 1
	}

	return out
}

func isHandleRune(r rune) bool {
	return r == '_' || r == '.' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)
}

// ValidHandle reports whether a registration name can be mentioned in full.
func ValidHandle(name string) bool {
	for _, r := range name {
		if !isHandleRune(r) {
			return false
		}
	}
	handle, ok := Normalize(name)
	return ok && handle == strings.ToLower(name)
}

func Normalize(candidate string) (string, bool) {
	candidate = strings.TrimPrefix(candidate, "@")
	if candidate == "" {
		return "", false
	}

	username := strings.ToLower(candidate)
	username = strings.TrimRight(username, ".")
	if username == "" {
		return "", false
	}

	runes := []rune(username)
	if len(runes) > maxLength {
		return "", false
	}

	first := runes[0]
	if first == '.' {
		return "", false
	}
	if first != '_' && !unicode.IsLetter(first) && !unicode.IsDigit(first) {
		return "", false
	}

	return username, true
}
