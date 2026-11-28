package service

import "testing"

func TestValidateUnifiedDiff(t *testing.T) {
	validOneFIle := `--- a/foo.go
+++ b/foo.go
@@ -1,3 +1,4 @@
 package main

+import "fmt"
 func main() {}
`

	validTwoFiles := `--- a/foo.go
+++ b/foo.go
@@ -1,2 +1,3 @@
 package main
+// comment
 func main() {}
--- a/bar.go
+++ b/bar.go
@@ -1,2 +1,2 @@
 package main
-// old
+// new
`

	missingHeaders := `@@ -1,2 +1,2 @@
 line
-old
+new
`

	binaryDiff := `--- a/image.png
+++ b/image.png
Binary files a/image.png and b/image.png differ
`

	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{name: "empty_string", input: "", wantErr: true},
		{name: "whitespace_only", input: "   \n  \t  ", wantErr: true},
		{name: "random_text", input: "this is not a diff at all", wantErr: true},
		{name: "valid_one_file", input: validOneFIle, wantErr: false},
		{name: "valid_two_files", input: validTwoFiles, wantErr: false},
		{name: "missing_headers", input: missingHeaders, wantErr: true},
		{name: "binary_diff_no_hunks", input: binaryDiff, wantErr: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateUnifiedDiff(tt.input)
			if tt.wantErr && err == nil {
				t.Errorf("expected error but got nil")
			}
			if !tt.wantErr && err != nil {
				t.Errorf("expected no error but got: %v", err)
			}
		})
	}
}

func TestDiffStats(t *testing.T) {
	content := `--- a/foo.go
+++ b/foo.go
@@ -1,3 +1,4 @@
 package main

+import "fmt"
+// added line
-// removed line
 func main() {}
`
	filesChanged, additions, deletions := DiffStats(content)
	if filesChanged != 1 {
		t.Errorf("expected filesChanged=1, got %d", filesChanged)
	}
	if additions != 2 {
		t.Errorf("expected additions=2, got %d", additions)
	}
	if deletions != 1 {
		t.Errorf("expected deletions=1, got %d", deletions)
	}
}
