package service

import (
	"fmt"
	"strings"

	"github.com/sourcegraph/go-diff/diff"
)

// ValidateUnifiedDiff parses and validates a unified diff string.
// Returns an error if the content is empty, malformed, or missing required headers/hunks.
// Binary file diffs (containing "Binary files" in the diff body) are allowed without hunks.
func ValidateUnifiedDiff(content string) error {
	if strings.TrimSpace(content) == "" {
		return fmt.Errorf("diff content is empty")
	}
	files, err := diff.ParseMultiFileDiff([]byte(content))
	if err != nil {
		return fmt.Errorf("invalid unified diff: %w", err)
	}
	if len(files) == 0 {
		return fmt.Errorf("diff must contain at least one file")
	}
	// isBinaryContent checks if the raw diff content contains a binary marker for fallback detection.
	// go-diff does not populate Extended for the standard git binary marker line.
	isBinaryContent := strings.Contains(content, "Binary files")
	for _, f := range files {
		if f.OrigName == "" || f.NewName == "" {
			return fmt.Errorf("diff file is missing ---/+++ headers")
		}
		// Binary diffs may have no hunks.
		// Check extended headers first, then fall back to raw content marker.
		isBinary := isBinaryContent
		for _, h := range f.Extended {
			if strings.Contains(h, "Binary files") {
				isBinary = true
				break
			}
		}
		if !isBinary && len(f.Hunks) == 0 {
			return fmt.Errorf("diff file %q has no hunks", f.NewName)
		}
	}
	return nil
}

// DiffStats computes files_changed, additions, and deletions for diff_meta.
func DiffStats(content string) (filesChanged, additions, deletions int) {
	files, err := diff.ParseMultiFileDiff([]byte(content))
	if err != nil {
		return 0, 0, 0
	}
	filesChanged = len(files)
	for _, f := range files {
		for _, h := range f.Hunks {
			for _, line := range strings.Split(string(h.Body), "\n") {
				if strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++") {
					additions++
				} else if strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---") {
					deletions++
				}
			}
		}
	}
	return
}
