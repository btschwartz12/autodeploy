package deploy

import (
	"os"
	"testing"
)

// skipWithoutGitHub skips integration tests that talk to the real GitHub API.
// They need a token in ./ghtoken and an "owner/repo" in ./ghrepo.
func skipWithoutGitHub(t *testing.T) {
	t.Helper()
	for _, f := range []string{"ghtoken", "ghrepo"} {
		if _, err := os.Stat(f); err != nil {
			t.Skipf("integration test: needs %s (and ghtoken/ghrepo) in the deploy package dir", f)
		}
	}
}
