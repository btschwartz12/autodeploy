package deploy

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func commitFile(t *testing.T, repo *git.Repository, dir, name, content string) plumbing.Hash {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
	wt, err := repo.Worktree()
	require.NoError(t, err)
	_, err = wt.Add(name)
	require.NoError(t, err)
	h, err := wt.Commit("commit "+content, &git.CommitOptions{
		Author: &object.Signature{Name: "t", Email: "t@example.com", When: time.Now()},
	})
	require.NoError(t, err)
	return h
}

// Simulates a force-push: upstream had A -> C and the deployed checkout is at
// C. Upstream then rewrites history to A -> B (B is a sibling of C, not a
// descendant). After fetching from the autodeploy remote, resetTo(B) must
// succeed and leave the worktree at B.
func TestResetToAfterForcePush(t *testing.T) {
	upDir := t.TempDir()
	up, err := git.PlainInit(upDir, false)
	require.NoError(t, err)
	a := commitFile(t, up, upDir, "f.txt", "A")
	c := commitFile(t, up, upDir, "f.txt", "C")

	// Deployed checkout at C, with an "autodeploy" remote pointing upstream.
	depDir := t.TempDir()
	dep, err := git.PlainClone(depDir, false, &git.CloneOptions{URL: upDir, RemoteName: "autodeploy"})
	require.NoError(t, err)
	head, err := dep.Head()
	require.NoError(t, err)
	assert.Equal(t, c, head.Hash())

	// Upstream rewrites history: back to A, then a new commit B.
	upWt, err := up.Worktree()
	require.NoError(t, err)
	require.NoError(t, upWt.Reset(&git.ResetOptions{Mode: git.HardReset, Commit: a}))
	b := commitFile(t, up, upDir, "f.txt", "B")
	assert.NotEqual(t, c, b)

	// Before fetching, B is unknown locally: resetting fails (the old bug).
	depWt, err := dep.Worktree()
	require.NoError(t, err)
	assert.Error(t, resetTo(depWt, b.String()))

	// Fetch (as pull() now does on non-fast-forward), then reset.
	err = dep.Fetch(&git.FetchOptions{
		RemoteName: "autodeploy",
		RefSpecs:   []config.RefSpec{"+refs/heads/*:refs/remotes/autodeploy/*"},
		Force:      true,
	})
	require.NoError(t, err)
	require.NoError(t, resetTo(depWt, b.String()))

	head, err = dep.Head()
	require.NoError(t, err)
	assert.Equal(t, b, head.Hash())
	got, err := os.ReadFile(filepath.Join(depDir, "f.txt"))
	require.NoError(t, err)
	assert.Equal(t, "B", string(got))
}
