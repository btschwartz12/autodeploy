package config

import (
	"testing"

	"github.com/go-git/go-git/v5"
	gitconfig "github.com/go-git/go-git/v5/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func remoteURLs(t *testing.T, r *git.Repository) []string {
	t.Helper()
	rem, err := r.Remote("autodeploy")
	require.NoError(t, err)
	return rem.Config().URLs
}

func TestEnsureRemoteCreatesMissing(t *testing.T) {
	r, err := git.PlainInit(t.TempDir(), false)
	require.NoError(t, err)
	require.NoError(t, ensureRemote(r, "https://github.com/owner/repo"))
	assert.Equal(t, []string{"https://github.com/owner/repo"}, remoteURLs(t, r))
}

// A remote created earlier with a typo (btschwartz/static instead of
// btschwartz12/static) used to be kept forever, breaking every deploy.
func TestEnsureRemoteRepairsWrongURL(t *testing.T) {
	r, err := git.PlainInit(t.TempDir(), false)
	require.NoError(t, err)
	_, err = r.CreateRemote(&gitconfig.RemoteConfig{
		Name: "autodeploy",
		URLs: []string{"https://github.com/btschwartz/static"},
	})
	require.NoError(t, err)

	require.NoError(t, ensureRemote(r, "https://github.com/btschwartz12/static"))
	assert.Equal(t, []string{"https://github.com/btschwartz12/static"}, remoteURLs(t, r))
}

func TestEnsureRemoteKeepsCorrectURL(t *testing.T) {
	r, err := git.PlainInit(t.TempDir(), false)
	require.NoError(t, err)
	require.NoError(t, ensureRemote(r, "https://github.com/owner/repo"))
	require.NoError(t, ensureRemote(r, "https://github.com/owner/repo"))
	assert.Equal(t, []string{"https://github.com/owner/repo"}, remoteURLs(t, r))
}
