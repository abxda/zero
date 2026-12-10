package sandbox

import "testing"

// A REPL-capable program whose stdin comes from a here-document, here-string or
// file runs that input and exits, so it must not be blocked as interactive. The
// same program started bare, and any non-REPL interactive program, still is.
func TestDetectInteractiveCommandStdinRedirection(t *testing.T) {
	cases := []struct {
		name        string
		command     string
		interactive bool
	}{
		{"python dash heredoc", "python3 - <<'EOF'\nimport sys\nprint(sys.version)\nEOF", false},
		{"python heredoc no dash", "python3 <<'EOF'\nprint(1)\nEOF", false},
		{"python tab heredoc", "python <<-EOF\n\tprint(1)\n\tEOF", false},
		{"python here-string", "python3 <<< 'print(1)'", false},
		{"node from file", "node < script.js", false},
		{"psql heredoc", "psql mydb <<'SQL'\nselect 1;\nSQL", false},
		{"sqlite heredoc", "sqlite3 app.db <<'SQL'\nselect 1;\nSQL", false},
		{"heredoc after other command", "python3 script.py && python3 - <<'EOF'\nprint(1)\nEOF", false},
		{"heredoc body mentions vim", "python3 - <<'EOF'\nprint('vim')\nEOF", false},

		{"bare python", "python3", true},
		{"python dash without redirect", "python3 -", true},
		{"python after and", "echo hi && python3", true},
		{"stderr redirect is not stdin", "python3 2< errors.txt", true},
		{"heredoc belongs to cat", "cat > notes.txt <<'EOF'\nhello\nEOF\npython3", true},
		{"editor with heredoc", "vim <<'EOF'\n:q\nEOF", true},
		{"pager with file", "less < notes.txt", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := DetectInteractiveCommand(tc.command, "linux")
			if got.Interactive != tc.interactive {
				t.Fatalf("DetectInteractiveCommand(%q).Interactive = %v (%s), want %v", tc.command, got.Interactive, got.Reason, tc.interactive)
			}
		})
	}
}
