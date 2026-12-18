package acestream

import (
	"context"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"m3u-gen-acestream/util/logger"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestEngineRequestTimeouts(t *testing.T) {
	log := logger.New(logger.FatalLevel, io.Discard)
	tests := []struct {
		name    string
		timeout time.Duration
		call    func(*Engine) error
	}{
		{
			name:    "get_version",
			timeout: requestTimeout,
			call: func(e *Engine) error {
				return e.getVersion(context.Background())
			},
		},
		{
			name:    "search page",
			timeout: requestTimeout,
			call: func(e *Engine) error {
				_, err := e.SearchAll(context.Background())
				return err
			},
		},
		{
			name:    "get_content_id",
			timeout: contentIDRequestTimeout,
			call: func(e *Engine) error {
				_, err := e.GetContentID(context.Background(), testInfohash)
				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var deadline time.Time
			transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
				deadline, _ = req.Context().Deadline()
				return nil, errors.New("test transport error")
			})
			engine := NewEngine(log, &http.Client{Transport: transport}, "engine:6878")

			require.Error(t, tt.call(engine))
			require.False(t, deadline.IsZero(), "request context must have a deadline")
			remaining := time.Until(deadline)
			assert.Greater(t, remaining, tt.timeout/2)
			assert.LessOrEqual(t, remaining, tt.timeout)
		})
	}
}
