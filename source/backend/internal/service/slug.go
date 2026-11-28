package service

import (
	"regexp"
	"strings"
)

var (
	nonAlphanumRe = regexp.MustCompile(`[^a-z0-9]+`)
)

// generateSlug converts a name into a URL-friendly slug.
// Lowercases, replaces non-alphanumeric sequences with hyphens, trims leading/trailing hyphens.
// Returns "project" if the result would be empty.
func generateSlug(name string) string {
	s := strings.ToLower(name)
	s = nonAlphanumRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		s = "project"
	}
	return s
}
