package acestream

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"m3u-gen-acestream/util/logger"
)

const testInfohash = "1111111111111111111111111111111111111111"

func newTestEngine(serverURL string) *Engine {
	addr := strings.TrimPrefix(serverURL, "http://")
	return NewEngine(logger.New(logger.FatalLevel, io.Discard), &http.Client{Timeout: time.Second * 5}, addr)
}

func TestGetContentID(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/server/api", r.URL.Path)
		assert.Equal(t, "3", r.URL.Query().Get("api_version"))
		assert.Equal(t, "get_content_id", r.URL.Query().Get("method"))
		assert.Equal(t, testInfohash, r.URL.Query().Get("infohash"))
		_, _ = w.Write([]byte(`{"result":{"content_id":"2222222222222222222222222222222222222222"},"error":null}`))
	}))
	defer server.Close()

	contentID, err := newTestEngine(server.URL).GetContentID(context.Background(), testInfohash)
	require.NoError(t, err)
	assert.Equal(t, "2222222222222222222222222222222222222222", contentID)
	assert.Equal(t, int32(1), requests.Load())
}

func TestGetContentIDErrors(t *testing.T) {
	tests := map[string]struct {
		status int
		body   string
	}{
		"engine API error": {
			status: http.StatusOK,
			body:   `{"result":null,"error":{"code":0,"message":"cannot get content id"}}`,
		},
		"empty Content ID": {
			status: http.StatusOK,
			body:   `{"result":{"content_id":""},"error":null}`,
		},
		"rate limited": {
			status: http.StatusTooManyRequests,
			body:   `{"error":{"code":0,"message":"rate limited"}}`,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				requests.Add(1)
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()

			_, err := newTestEngine(server.URL).GetContentID(context.Background(), testInfohash)
			require.Error(t, err)
			assert.Equal(t, int32(1), requests.Load(), "must not retry")
		})
	}
}
