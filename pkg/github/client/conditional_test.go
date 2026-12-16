package githubclient

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func get(t *testing.T, ctx context.Context, client *http.Client, url string) (*http.Response, string, error) {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	require.NoError(t, err)
	res, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	return res, string(body), nil
}

func TestConditionalTransportRevalidatesActionsResponses(t *testing.T) {
	var calls, revalidated atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		w.Header().Set("X-Ratelimit-Remaining", fmt.Sprint(100-n))
		if r.Header.Get("If-None-Match") == `"v1"` {
			revalidated.Add(1)
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Etag", `"v1"`)
		w.Header().Set("Link", `<x?page=2>; rel="next"`)
		_, _ = fmt.Fprint(w, "body")
	}))
	defer server.Close()
	client := &http.Client{Transport: newConditionalTransport(nil)}

	for i := range 2 {
		res, body, err := get(t, t.Context(), client, server.URL+"/actions/runs")
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, res.StatusCode)
		assert.Equal(t, "body", body)
		assert.NotEmpty(t, res.Header.Get("Link"))
		assert.Equal(t, fmt.Sprint(99-i), res.Header.Get("X-Ratelimit-Remaining"))
	}
	assert.Equal(t, int32(1), revalidated.Load())

	for range 2 {
		_, _, err := get(t, t.Context(), client, server.URL+"/issues")
		require.NoError(t, err)
	}
	assert.Equal(t, int32(1), revalidated.Load(), "other endpoints are left alone")
}

func TestConditionalTransportMergesConcurrentRequests(t *testing.T) {
	var calls atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			close(started)
		}
		<-release
		_, _ = fmt.Fprint(w, "body")
	}))
	defer server.Close()
	transport := newConditionalTransport(nil)
	client := &http.Client{Transport: transport}

	canceled, cancel := context.WithCancel(t.Context())
	first := make(chan error)
	go func() {
		_, _, err := get(t, canceled, client, server.URL+"/actions/runs")
		first <- err
	}()
	<-started
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, body, err := get(t, t.Context(), client, server.URL+"/actions/runs")
			assert.NoError(t, err)
			assert.Equal(t, "body", body)
		}()
	}
	cancel()
	require.ErrorIs(t, <-first, context.Canceled)
	close(release)
	wg.Wait()
	// Followers that joined before the reply share it; one that was not yet waiting may
	// make its own request.
	assert.Less(t, calls.Load(), int32(5))
}
