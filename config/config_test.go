package config

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/goccy/go-yaml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"m3u-gen-acestream/util/logger"
)

func TestInitDefault(t *testing.T) {
	log := logger.New(logger.FatalLevel, io.Discard)
	path := filepath.Join(t.TempDir(), "config.yaml")

	_, isNew, err := Init(log, path)
	assert.NoError(t, err)
	assert.True(t, isNew, "should create a new config")

	cfg, isNew, err := Init(log, path)
	assert.NoError(t, err)
	assert.False(t, isNew, "should read existing config")
	defCfg, _ := newDefCfg()
	assert.Equal(t, defCfg, cfg, "should read the same config as written")

	// Test formatting of comments in the default config.
	bytes, err := os.ReadFile(path)
	assert.NoError(t, err)
	out := string(bytes)
	assert.Contains(t, out, "engineAddr: 127.0.0.1:6878\n#\n# Playlists",
		"should separate keys with an empty comment line")
	assert.Contains(t, out, "# {{.ContentID}}", "should document the ContentID template variable")
	assert.Contains(t, out,
		"  # http://{{.EngineAddr}}/ace/getstream?infohash={{.Infohash}}",
		"should show the infohash link format")
	assert.Contains(t, out,
		"  # http://{{.EngineAddr}}/ace/getstream?content_id={{.ContentID}}",
		"should show the Content ID link format")
	assert.Contains(t, out, "  contentIdWorkers: 4\n#\n# HLS format",
		"should separate playlists with an empty comment line")
	assert.Contains(t, out, "  # Example:\n  # nameRxFilter:\n  # - '.*keep", "should write examples above the key")
	assert.NotRegexp(t, `(?m)^$`, strings.TrimSuffix(out, "\n"), "should not write blank lines")
	assert.NotRegexp(t, `(?m) $`, out, "should not write trailing spaces")
}

func TestInitAddsMissingContentIDWorkers(t *testing.T) {
	log := logger.New(logger.FatalLevel, io.Discard)
	path := filepath.Join(t.TempDir(), "config.yaml")
	_, _, err := Init(log, path)
	require.NoError(t, err)

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	block := "  #\n" +
		"  # Number of simultaneous Content ID lookups for this playlist.\n" +
		"  # Used only when entryTemplate references .ContentID.\n" +
		"  # Higher values are faster but may hit Ace Stream rate limits.\n" +
		"  # Must be greater than 0.\n" +
		"  contentIdWorkers: 4\n"
	oldConfig := strings.Replace(string(data), block, "", 1)
	oldConfig = strings.ReplaceAll(oldConfig, "  contentIdWorkers: 4\n", "")
	require.NotEqual(t, string(data), oldConfig)
	require.NoError(t, os.WriteFile(path, []byte(oldConfig), 0644))

	cfg, isNew, err := Init(log, path)
	require.NoError(t, err)
	assert.False(t, isNew)
	for idx := range cfg.Playlists {
		require.NotNil(t, cfg.Playlists[idx].ContentIDWorkers)
		assert.Equal(t, 4, *cfg.Playlists[idx].ContentIDWorkers)
	}

	updated, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, 3, strings.Count(string(updated), "  contentIdWorkers: 4\n"))
	assert.Contains(t, string(updated), "# Number of simultaneous Content ID lookups for this playlist.")
}

func TestInitRejectsInvalidContentIDWorkers(t *testing.T) {
	tests := map[string]string{
		"zero":     "  contentIdWorkers: 0\n",
		"negative": "  contentIdWorkers: -1\n",
	}

	for name, replacement := range tests {
		t.Run(name, func(t *testing.T) {
			log := logger.New(logger.FatalLevel, io.Discard)
			path := filepath.Join(t.TempDir(), "config.yaml")
			_, _, err := Init(log, path)
			require.NoError(t, err)

			data, err := os.ReadFile(path)
			require.NoError(t, err)
			invalid := strings.Replace(string(data), "  contentIdWorkers: 4\n", replacement, 1)
			require.NotEqual(t, string(data), invalid)
			require.NoError(t, os.WriteFile(path, []byte(invalid), 0644))

			_, _, err = Init(log, path)
			assert.ErrorContains(t, err, "contentIdWorkers must be greater than 0")
		})
	}
}

func TestAddNewOption(t *testing.T) {
	log := logger.New(logger.FatalLevel, io.Discard)
	path := "$.playlists[0].newOption"
	defComment := yaml.HeadComment("", " New option.")
	defCommentMap := yaml.CommentMap{path: []*yaml.Comment{defComment}}

	// Missing option.
	var opt *int
	commentMap := yaml.CommentMap{}
	assert.True(t, addNewOption(log, &opt, 5, path, commentMap, defCommentMap), "should add missing option")
	assert.Equal(t, 5, *opt, "should set default value")
	assert.Equal(t, defCommentMap, commentMap, "should add default comment")

	// Present option, even with zero value.
	opt = new(0)
	commentMap = yaml.CommentMap{}
	assert.False(t, addNewOption(log, &opt, 5, path, commentMap, defCommentMap), "should not add present option")
	assert.Equal(t, 0, *opt, "should keep value")
	assert.Empty(t, commentMap, "should not add comment")
}
