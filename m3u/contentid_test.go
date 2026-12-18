package m3u

import (
	"crypto/sha1"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"m3u-gen-acestream/acestream"
	"m3u-gen-acestream/config"
	"m3u-gen-acestream/util/logger"
	"m3u-gen-acestream/util/network"
)

func newContentIDTestPlaylist(outputPath, entryTemplate string) config.Playlist {
	return config.Playlist{
		OutputPath:                   outputPath,
		HeaderTemplate:               "#EXTM3U\n",
		EntryTemplate:                entryTemplate,
		StatusFilter:                 []int{2},
		AvailabilityThreshold:        0,
		AvailabilityUpdatedThreshold: time.Hour,
		ContentIDWorkers:             new(4),
	}
}

func newContentIDTestResults(names ...string) []acestream.SearchResult {
	items := make([]acestream.Item, 0, len(names))
	for idx, name := range names {
		items = append(items, acestream.Item{
			Name:                  name,
			Infohash:              fmt.Sprintf("%040x", idx+1),
			Status:                2,
			AvailabilityUpdatedAt: time.Now().Unix(),
		})
	}
	return []acestream.SearchResult{{Name: "channels", Items: items}}
}

func newContentIDTestGenerator(log *logger.Logger, cfg *config.Config) *Generator {
	httpClient := network.NewHTTPClient(0)
	engine := acestream.NewEngine(log, httpClient, cfg.EngineAddr)
	return NewGenerator(log, cfg, engine, acestream.NewChecker(httpClient))
}

func TestGenerateResolvesContentIDsOnceForAllPlaylists(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		assert.Equal(t, "/server/api", r.URL.Path)
		assert.Equal(t, "get_content_id", r.URL.Query().Get("method"))
		infohash := r.URL.Query().Get("infohash")
		contentID := fmt.Sprintf("%x", sha1.Sum([]byte(infohash)))
		_, _ = fmt.Fprintf(w, `{"result":{"content_id":"%s"},"error":null}`, contentID)
	}))
	defer server.Close()

	dir := t.TempDir()
	results := newContentIDTestResults("Channel B", "Channel A")
	// Same infohash is emitted by two different sources.
	results[0].Items[1].Infohash = results[0].Items[0].Infohash

	cfg := &config.Config{
		EngineAddr: strings.TrimPrefix(server.URL, "http://"),
		Playlists: []config.Playlist{
			newContentIDTestPlaylist(
				filepath.Join(dir, "first.m3u"),
				"#EXTINF:-1,{{.Name}}\nhttp://{{.EngineAddr}}/ace/getstream?content_id={{.ContentID}}\n",
			),
			newContentIDTestPlaylist(filepath.Join(dir, "second.m3u"), "{{.Name}}|{{.ContentID}}\n"),
		},
	}

	log := logger.New(logger.FatalLevel, io.Discard)
	require.NoError(t, newContentIDTestGenerator(log, cfg).Generate(results))

	// Two entries, but one unique infohash. Both playlists share the same lookup.
	assert.Equal(t, int32(1), requests.Load())

	infohash := results[0].Items[0].Infohash
	contentID := fmt.Sprintf("%x", sha1.Sum([]byte(infohash)))
	addr := cfg.EngineAddr

	first, err := os.ReadFile(filepath.Join(dir, "first.m3u"))
	require.NoError(t, err)
	assert.Equal(t, fmt.Sprintf(
		"#EXTM3U\n#EXTINF:-1,Channel A\nhttp://%s/ace/getstream?content_id=%s\n"+
			"#EXTINF:-1,Channel B\nhttp://%s/ace/getstream?content_id=%s\n",
		addr, contentID, addr, contentID,
	), string(first))

	second, err := os.ReadFile(filepath.Join(dir, "second.m3u"))
	require.NoError(t, err)
	assert.Equal(t, fmt.Sprintf("#EXTM3U\nChannel A|%s\nChannel B|%s\n", contentID, contentID), string(second))
}

func TestGenerateSkipsContentIDLookupsWhenTemplateDoesNotUseIt(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		requests.Add(1)
	}))
	defer server.Close()

	dir := t.TempDir()
	cfg := &config.Config{
		EngineAddr: strings.TrimPrefix(server.URL, "http://"),
		Playlists: []config.Playlist{
			newContentIDTestPlaylist(filepath.Join(dir, "playlist.m3u"), "{{.Name}}|{{.Infohash}}\n"),
		},
	}

	log := logger.New(logger.FatalLevel, io.Discard)
	require.NoError(t, newContentIDTestGenerator(log, cfg).Generate(newContentIDTestResults("Channel A")))

	assert.Zero(t, requests.Load(), "Content ID API must only be used when a template references it")
	content, err := os.ReadFile(filepath.Join(dir, "playlist.m3u"))
	require.NoError(t, err)
	assert.Contains(t, string(content), "Channel A|0000000000000000000000000000000000000001")
}

func TestGenerateSkipsEntryWhenContentIDLookupFails(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Query().Get("infohash") == "0000000000000000000000000000000000000001" {
			_, _ = w.Write([]byte(`{"result":null,"error":{"code":0,"message":"cannot get content id"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"result":{"content_id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"error":null}`))
	}))
	defer server.Close()

	dir := t.TempDir()
	cfg := &config.Config{
		EngineAddr: strings.TrimPrefix(server.URL, "http://"),
		Playlists: []config.Playlist{
			newContentIDTestPlaylist(filepath.Join(dir, "playlist.m3u"), "{{.Name}}|{{.ContentID}}\n"),
		},
	}

	log := logger.New(logger.FatalLevel, io.Discard)
	require.NoError(t, newContentIDTestGenerator(log, cfg).Generate(
		newContentIDTestResults("Channel A", "Channel B")))

	content, err := os.ReadFile(filepath.Join(dir, "playlist.m3u"))
	require.NoError(t, err)
	assert.Equal(t, "#EXTM3U\nChannel B|aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\n", string(content))
	assert.Equal(t, int32(2), requests.Load(), "failed lookup must not be retried")
}

func TestGenerateLimitsContentIDConcurrency(t *testing.T) {
	const (
		sourceCount = 12
		workers     = 3
	)
	names := make([]string, 0, sourceCount)
	for i := range sourceCount {
		names = append(names, fmt.Sprintf("Channel %02d", i+1))
	}

	var requests atomic.Int32
	var inFlight atomic.Int32
	var maxInFlight atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		cur := inFlight.Add(1)
		for {
			prev := maxInFlight.Load()
			if cur <= prev || maxInFlight.CompareAndSwap(prev, cur) {
				break
			}
		}
		time.Sleep(time.Millisecond * 30)
		inFlight.Add(-1)

		infohash := r.URL.Query().Get("infohash")
		_, _ = fmt.Fprintf(w, `{"result":{"content_id":"%x"},"error":null}`, sha1.Sum([]byte(infohash)))
	}))
	defer server.Close()

	dir := t.TempDir()
	playlist := newContentIDTestPlaylist(
		filepath.Join(dir, "playlist.m3u"),
		"{{.Name}}|{{.ContentID}}\n",
	)
	playlist.ContentIDWorkers = new(workers)
	cfg := &config.Config{
		EngineAddr: strings.TrimPrefix(server.URL, "http://"),
		Playlists:  []config.Playlist{playlist},
	}

	log := logger.New(logger.FatalLevel, io.Discard)
	require.NoError(t, newContentIDTestGenerator(log, cfg).Generate(newContentIDTestResults(names...)))

	content, err := os.ReadFile(filepath.Join(dir, "playlist.m3u"))
	require.NoError(t, err)
	assert.Equal(t, sourceCount+1, strings.Count(string(content), "\n"))
	assert.Equal(t, int32(sourceCount), requests.Load())
	assert.LessOrEqual(t, maxInFlight.Load(), int32(workers), "worker limit must be respected")
	assert.Greater(t, maxInFlight.Load(), int32(1), "lookups should run concurrently")
}
