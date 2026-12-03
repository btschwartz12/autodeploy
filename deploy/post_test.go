package deploy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseComposeStates(t *testing.T) {
	// All running: healthy.
	assert.NoError(t, parseComposeStates("server running\ncloudflared running\n"))

	// The old check passed this: cloudflared is Up but the app is not.
	err := parseComposeStates("server exited\ncloudflared running\n")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "server=exited")

	err = parseComposeStates("server restarting\ncloudflared running")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "server=restarting")

	// No containers at all is not healthy.
	assert.Error(t, parseComposeStates(""))
	assert.Error(t, parseComposeStates("\n\n"))
}

func TestCheckHTTP(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer ok.Close()
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer bad.Close()

	ctx := context.Background()
	assert.NoError(t, checkHTTP(ctx, ok.Client(), ok.URL))

	err := checkHTTP(ctx, bad.Client(), bad.URL)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "502")

	// Nothing listening.
	bad.Close()
	assert.Error(t, checkHTTP(ctx, http.DefaultClient, bad.URL))

	// Malformed URL.
	assert.Error(t, checkHTTP(ctx, http.DefaultClient, "://nope"))
}
