package githubclient

import (
	"bytes"
	"context"
	"io"
	"maps"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	maxETagEntryBytes     = 2 << 20
	maxETagCacheBytes     = 32 << 20
	conditionalGetTimeout = time.Minute
)

// conditionalTransport revalidates Actions responses with their ETag, since GitHub does
// not count a 304 against the rate limit, and merges identical requests made at the same
// time by several panels. It belongs to one data source instance, so to one credential.
type conditionalTransport struct {
	base http.RoundTripper

	mu       sync.Mutex
	entries  map[string]storedResponse
	size     int
	inflight map[string]*sharedRequest
}

type storedResponse struct {
	status int
	header http.Header
	body   []byte
}

type sharedRequest struct {
	done     chan struct{}
	response storedResponse
	err      error
}

func newConditionalTransport(base http.RoundTripper) *conditionalTransport {
	if base == nil {
		base = http.DefaultTransport
	}
	return &conditionalTransport{base: base, entries: map[string]storedResponse{}, inflight: map[string]*sharedRequest{}}
}

func (t *conditionalTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodGet || !strings.Contains(req.URL.Path, "/actions/") {
		return t.base.RoundTrip(req)
	}
	key := req.URL.String() + "\n" + req.Header.Get("Accept")

	t.mu.Lock()
	call := t.inflight[key]
	if call == nil {
		call = &sharedRequest{done: make(chan struct{})}
		t.inflight[key] = call
		// Detached, so that one canceled query does not fail the others waiting on it.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(req.Context()), conditionalGetTimeout)
		go func(req *http.Request) {
			defer cancel()
			call.response, call.err = t.fetch(req, key)
			t.mu.Lock()
			delete(t.inflight, key)
			t.mu.Unlock()
			close(call.done)
		}(req.Clone(ctx))
	}
	t.mu.Unlock()

	select {
	case <-req.Context().Done():
		return nil, req.Context().Err()
	case <-call.done:
	}
	if call.err != nil {
		return nil, call.err
	}
	return &http.Response{
		Status:        http.StatusText(call.response.status),
		StatusCode:    call.response.status,
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
		Header:        call.response.header.Clone(),
		Body:          io.NopCloser(bytes.NewReader(call.response.body)),
		ContentLength: int64(len(call.response.body)),
		Request:       req,
	}, nil
}

func (t *conditionalTransport) fetch(req *http.Request, key string) (storedResponse, error) {
	t.mu.Lock()
	cached, found := t.entries[key]
	t.mu.Unlock()
	if found {
		req.Header.Set("If-None-Match", cached.header.Get("Etag"))
	}

	res, err := t.base.RoundTrip(req)
	if err != nil {
		return storedResponse{}, err
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return storedResponse{}, err
	}

	if found && res.StatusCode == http.StatusNotModified {
		// Keep the cached headers such as Link, with the current rate limit values.
		header := cached.header.Clone()
		maps.Copy(header, res.Header)
		return storedResponse{cached.status, header, cached.body}, nil
	}
	response := storedResponse{res.StatusCode, res.Header, body}
	if res.StatusCode == http.StatusOK && res.Header.Get("Etag") != "" && len(body) <= maxETagEntryBytes {
		t.store(key, response)
	}
	return response, nil
}

func (t *conditionalTransport) store(key string, response storedResponse) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.size -= len(t.entries[key].body)
	delete(t.entries, key)
	for old, entry := range t.entries {
		if t.size+len(response.body) <= maxETagCacheBytes {
			break
		}
		t.size -= len(entry.body)
		delete(t.entries, old)
	}
	t.entries[key] = response
	t.size += len(response.body)
}
