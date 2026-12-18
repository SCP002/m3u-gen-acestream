package config

import (
	"fmt"
	"io/fs"
	"os"
	"text/template"
	"time"

	"github.com/cockroachdb/errors"
	"github.com/dlclark/regexp2"
	"github.com/goccy/go-yaml"

	"m3u-gen-acestream/util/logger"
)

// Config represents program configuration.
type Config struct {
	EngineAddr string     `yaml:"engineAddr"`
	Playlists  []Playlist `yaml:"playlists"`
}

// Playlist represents a set of parameters for M3U playlist generation, such as output path,
// templates and filter criteria.
type Playlist struct {
	OutputPath                   string              `yaml:"outputPath"`
	HeaderTemplate               string              `yaml:"headerTemplate"`
	EntryTemplate                string              `yaml:"entryTemplate"`
	CategoryRxToCategoryMap      map[string]string   `yaml:"categoryRxToCategoryMap"`
	NameRxToCategoriesMap        map[string][]string `yaml:"nameRxToCategoriesMap"`
	NameRxFilter                 []string            `yaml:"nameRxFilter"`
	NameRxBlacklist              []string            `yaml:"nameRxBlacklist"`
	CategoriesFilter             []string            `yaml:"categoriesFilter"`
	CategoriesFilterStrict       bool                `yaml:"categoriesFilterStrict"`
	CategoriesBlacklist          []string            `yaml:"categoriesBlacklist"`
	LanguagesFilter              []string            `yaml:"languagesFilter"`
	LanguagesFilterStrict        bool                `yaml:"languagesFilterStrict"`
	LanguagesBlacklist           []string            `yaml:"languagesBlacklist"`
	CountriesFilter              []string            `yaml:"countriesFilter"`
	CountriesFilterStrict        bool                `yaml:"countriesFilterStrict"`
	CountriesBlacklist           []string            `yaml:"countriesBlacklist"`
	StatusFilter                 []int               `yaml:"statusFilter"`
	AvailabilityThreshold        float64             `yaml:"availabilityThreshold"`
	AvailabilityUpdatedThreshold time.Duration       `yaml:"availabilityUpdatedThreshold"`
	RemoveDeadSources            bool                `yaml:"removeDeadSources"`
	UseMpegTsAnalyzer            bool                `yaml:"useMpegTsAnalyzer"`
	CheckRespTimeout             time.Duration       `yaml:"checkRespTimeout"`
	RemoveDeadLinkTemplate       string              `yaml:"removeDeadLinkTemplate"`
	RemoveDeadWorkers            int                 `yaml:"removeDeadWorkers"`
	ContentIDWorkers             *int                `yaml:"contentIdWorkers"`
}

// Init returns config instance and false if config at `filePath` already exists.
//
// If config does not exist, creates a default one, returns an empty instance and true.
func Init(log *logger.Logger, filePath string) (*Config, bool, error) {
	log.Info("Reading config")

	var cfg Config
	commentMap := yaml.CommentMap{}
	defCfg, defCommentMap := newDefCfg()

	readConfig := func() error {
		bytes, err := os.ReadFile(filePath)
		if err != nil {
			return err
		}
		err = yaml.UnmarshalWithOptions(bytes, &cfg, yaml.CommentToMap(commentMap))
		return errors.Wrap(err, "Decode config file")
	}

	writeConfig := func(cfg *Config, comments yaml.CommentMap) error {
		bytes, err := yaml.MarshalWithOptions(cfg, yaml.WithComment(comments),
			yaml.UseLiteralStyleIfMultiline(true), yaml.UseSingleQuote(true))
		if err != nil {
			return errors.Wrap(err, "Encode config file")
		}
		return os.WriteFile(filePath, bytes, 0644)
	}

	validateConfig := func() error {
		for _, playlist := range cfg.Playlists {
			for rx := range playlist.CategoryRxToCategoryMap {
				if _, err := regexp2.Compile(rx, regexp2.RE2); err != nil {
					return errors.Wrapf(err, "Cannot compile regular expression:\n%v\nin categoryRxToCategoryMap", rx)
				}
			}
			for rx := range playlist.NameRxToCategoriesMap {
				if _, err := regexp2.Compile(rx, regexp2.RE2); err != nil {
					return errors.Wrapf(err, "Cannot compile regular expression:\n%v:\nin nameRxToCategoriesMap", rx)
				}
			}
			for _, rx := range playlist.NameRxFilter {
				if _, err := regexp2.Compile(rx, regexp2.RE2); err != nil {
					return errors.Wrapf(err, "Cannot compile regular expression:\n%v\nin nameRxFilter", rx)
				}
			}
			for _, rx := range playlist.NameRxBlacklist {
				if _, err := regexp2.Compile(rx, regexp2.RE2); err != nil {
					return errors.Wrapf(err, "Cannot compile regular expression:\n%v\nin nameRxBlacklist", rx)
				}
			}
			if _, err := template.New("").Parse(playlist.EntryTemplate); err != nil {
				return errors.Wrapf(err, "Cannot parse template:\n%v\nin entryTemplate", playlist.EntryTemplate)
			}
			if _, err := template.New("").Parse(playlist.RemoveDeadLinkTemplate); err != nil {
				return errors.Wrapf(err, "Cannot parse template:\n%v\nin removeDeadLinkTemplate",
					playlist.RemoveDeadLinkTemplate)
			}
			if playlist.ContentIDWorkers != nil && *playlist.ContentIDWorkers <= 0 {
				return errors.Newf("contentIdWorkers must be greater than 0 in playlist %q", playlist.OutputPath)
			}
		}
		return nil
	}

	addNewOptions := func() error {
		modified := false
		for idx := range cfg.Playlists {
			path := fmt.Sprintf("$.playlists[%v].contentIdWorkers", idx)
			modified = addNewOption(log, &cfg.Playlists[idx].ContentIDWorkers, 4, path,
				commentMap, defCommentMap) || modified
		}
		if modified {
			return errors.Wrap(writeConfig(&cfg, commentMap), "Write config")
		}
		return nil
	}

	// Read config or create a new one if it does not exist.
	if err := readConfig(); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			log.Info("Config file not found, creating a default")
			if err := writeConfig(defCfg, defCommentMap); err != nil {
				return &cfg, false, errors.Wrap(err, "Write default config")
			}
			return &cfg, true, nil
		} else {
			return &cfg, false, errors.Wrap(err, "Read config")
		}
	}

	if err := validateConfig(); err != nil {
		return &cfg, false, errors.Wrap(err, "Validate config")
	}

	if err := addNewOptions(); err != nil {
		return &cfg, false, errors.Wrap(err, "Add new options")
	}

	return &cfg, false, nil
}

// addNewOption sets option `opt` to `defVal` and adds its default comment from `defCommentMap` by `path` to
// `commentMap` if the option is missing in config. Returns true if the option was added.
//
// Option must be a pointer to tell a missing value from zero.
func addNewOption[T any](log *logger.Logger, opt **T, defVal T, path string,
	commentMap, defCommentMap yaml.CommentMap,
) bool {
	if *opt != nil {
		return false
	}
	log.InfoFi("Adding new config option", "path", path, "value", defVal)
	*opt = &defVal
	commentMap[path] = defCommentMap[path]
	return true
}

// newDefCfg returns new default config and comment map.
func newDefCfg() (*Config, yaml.CommentMap) {
	headerLine := `#EXTM3U url-tvg="http://epg.one/epg2.xml.gz" tvg-shift=0 deinterlace=1 m3uautoload=1` + "\n"
	entryLine1 := `#EXTINF:-1 group-title="{{.Categories}}",{{.Name}}` + "\n"
	entryMpegtsLink := `http://{{.EngineAddr}}/ace/getstream?infohash={{.Infohash}}` + "\n"
	entryHlsLink := `http://{{.EngineAddr}}/ace/manifest.m3u8?infohash={{.Infohash}}` + "\n"
	entryHttpAceProxyLink := `http://127.0.0.1:8000/infohash/{{.Infohash}}/stream.mp4` + "\n"
	removeDeadLink := `http://{{.EngineAddr}}/ace/getstream?infohash={{.Infohash}}`

	regexpNonDefault := `^(?!.*(informational|entertaining|educational|movies|documentaries|sport|fashion|music|` +
		`regional|ethnic|religion|teleshop|erotic_18_plus|other_18_plus|cyber_games|amateur|webcam)).*`

	cfg := &Config{
		EngineAddr: "127.0.0.1:6878",
		Playlists: []Playlist{
			{
				OutputPath:                   "./out/playlist-mpegts-all.m3u8",
				HeaderTemplate:               headerLine,
				EntryTemplate:                entryLine1 + entryMpegtsLink,
				CategoryRxToCategoryMap:      map[string]string{regexpNonDefault: "other"},
				NameRxToCategoriesMap:        map[string][]string{},
				NameRxFilter:                 []string{},
				NameRxBlacklist:              []string{},
				CategoriesFilter:             []string{},
				CategoriesFilterStrict:       false,
				CategoriesBlacklist:          []string{},
				LanguagesFilter:              []string{},
				LanguagesFilterStrict:        false,
				LanguagesBlacklist:           []string{},
				CountriesFilter:              []string{},
				CountriesFilterStrict:        false,
				CountriesBlacklist:           []string{},
				StatusFilter:                 []int{2},
				AvailabilityThreshold:        1.0,
				AvailabilityUpdatedThreshold: time.Hour * 12 * 3,
				RemoveDeadSources:            false,
				UseMpegTsAnalyzer:            false,
				CheckRespTimeout:             time.Second * 30,
				RemoveDeadLinkTemplate:       removeDeadLink,
				RemoveDeadWorkers:            1,
				ContentIDWorkers:             new(4),
			},
			{
				OutputPath:                   "./out/playlist-hls-tv-+-music-+-no-category.m3u8",
				HeaderTemplate:               headerLine,
				EntryTemplate:                entryLine1 + entryHlsLink,
				CategoryRxToCategoryMap:      map[string]string{`(?i)^tv$`: "television", `^$`: "unknown"},
				NameRxToCategoriesMap:        map[string][]string{},
				NameRxFilter:                 []string{},
				NameRxBlacklist:              []string{},
				CategoriesFilter:             []string{"tv", "music", "unknown"},
				CategoriesFilterStrict:       false,
				CategoriesBlacklist:          []string{},
				LanguagesFilter:              []string{},
				LanguagesFilterStrict:        false,
				LanguagesBlacklist:           []string{},
				CountriesFilter:              []string{},
				CountriesFilterStrict:        false,
				CountriesBlacklist:           []string{},
				StatusFilter:                 []int{2},
				AvailabilityThreshold:        1.0,
				AvailabilityUpdatedThreshold: time.Hour * 12 * 3,
				RemoveDeadSources:            false,
				UseMpegTsAnalyzer:            false,
				CheckRespTimeout:             time.Second * 30,
				RemoveDeadLinkTemplate:       removeDeadLink,
				RemoveDeadWorkers:            1,
				ContentIDWorkers:             new(4),
			},
			{
				OutputPath:                   "./out/playlist-httpaceproxy-all-but-porn.m3u8",
				HeaderTemplate:               headerLine,
				EntryTemplate:                entryLine1 + entryHttpAceProxyLink,
				CategoryRxToCategoryMap:      map[string]string{},
				NameRxToCategoriesMap:        map[string][]string{},
				NameRxFilter:                 []string{},
				NameRxBlacklist:              []string{`(?i).*erotic.*`, `(?i).*porn.*`, `(?i).*18\+.*`},
				CategoriesFilter:             []string{},
				CategoriesFilterStrict:       false,
				CategoriesBlacklist:          []string{"erotic_18_plus", "18+"},
				LanguagesFilter:              []string{},
				LanguagesFilterStrict:        false,
				LanguagesBlacklist:           []string{},
				CountriesFilter:              []string{},
				CountriesFilterStrict:        false,
				CountriesBlacklist:           []string{},
				StatusFilter:                 []int{2},
				AvailabilityThreshold:        1.0,
				AvailabilityUpdatedThreshold: time.Hour * 12 * 3,
				RemoveDeadSources:            false,
				UseMpegTsAnalyzer:            false,
				CheckRespTimeout:             time.Second * 30,
				RemoveDeadLinkTemplate:       removeDeadLink,
				RemoveDeadWorkers:            1,
				ContentIDWorkers:             new(4),
			},
		},
	}

	commentMap := yaml.CommentMap{
		"$.engineAddr": []*yaml.Comment{
			yaml.HeadComment(" Ace Stream Engine address in host:port format."),
		},
		"$.playlists": []*yaml.Comment{
			yaml.HeadComment("", " Playlists to generate."),
		},
		"$.playlists[0]": []*yaml.Comment{
			yaml.HeadComment(
				"",
				" MPEG-TS format, all.",
				" Change any non-default category to 'other'.",
			),
		},
		"$.playlists[0].outputPath": []*yaml.Comment{
			yaml.HeadComment("", " Destination file path to write the playlist to."),
		},
		"$.playlists[0].headerTemplate": []*yaml.Comment{
			yaml.HeadComment("", " Template for the header of the M3U file."),
		},
		"$.playlists[0].entryTemplate": []*yaml.Comment{
			yaml.HeadComment(
				"",
				" Template for each channel. Available variables are:",
				" {{.Name}}",
				" {{.Infohash}}",
				" {{.ContentID}}",
				" {{.Categories}}",
				" {{.Countries}}",
				" {{.Languages}}",
				" {{.EngineAddr}}",
				" {{.TVGName}}",
				" {{.IconURL}}",
				" Example links:",
				" http://{{.EngineAddr}}/ace/getstream?infohash={{.Infohash}}",
				" http://{{.EngineAddr}}/ace/getstream?content_id={{.ContentID}}",
			),
		},
		"$.playlists[0].categoryRxToCategoryMap": []*yaml.Comment{
			yaml.HeadComment(
				"",
				" Change categories matching regular expressions (keys) to strings (values).",
				" Use the '^$' regular expression to match unset categories.",
				" Example:",
				" categoryRxToCategoryMap:",
				"   '^category regexp A$': 'becomes category B'",
				"   '^category regexp C$': 'becomes category D'",
			),
		},
		"$.playlists[0].nameRxToCategoriesMap": []*yaml.Comment{
			yaml.HeadComment(
				"",
				" Set categories of channels whose name matches regular expressions (keys)",
				" to lists of strings (values).",
				" Example:",
				" nameRxToCategoriesMap:",
				"   '^name regexp A$':",
				"   - 'will have category B'",
				"   - 'and category C'",
				"   '^name regexp D$':",
				"   - 'will have category E'",
				"   - 'and category F'",
			),
		},
		"$.playlists[0].nameRxFilter": []*yaml.Comment{
			yaml.HeadComment(
				"",
				" Only keep channels whose name matches any of these regular expressions.",
				" Example:",
				" nameRxFilter:",
				" - '.*keep channels matching name A.*'",
				" - '.*keep channels matching name B.*'",
			),
		},
		"$.playlists[0].nameRxBlacklist": []*yaml.Comment{
			yaml.HeadComment(
				"",
				" Remove channels whose name matches any of these regular expressions.",
				" Example:",
				" nameRxBlacklist:",
				" - '.*remove channels matching name A.*'",
				" - '.*remove channels matching name B.*'",
			),
		},
		"$.playlists[0].categoriesFilter": []*yaml.Comment{
			yaml.HeadComment(
				"",
				" Only keep channels whose category equals any of these.",
				" See https://docs.acestream.net/developers/knowledge-base/list-of-categories/",
				" for the list of known (but not all possible) categories.",
				" Use an empty string to include results with unset category.",
				" Example:",
				" categoriesFilter:",
				" - 'keep channels with category A'",
				" - 'keep channels with category B'",
			),
		},
		"$.playlists[0].categoriesFilterStrict": []*yaml.Comment{
			yaml.HeadComment(
				"",
				" If true, only keep channels with categories that are in the filter and no others.",
			),
		},
		"$.playlists[0].categoriesBlacklist": []*yaml.Comment{
			yaml.HeadComment(
				"",
				" Remove channels whose category equals any of these.",
				" See https://docs.acestream.net/developers/knowledge-base/list-of-categories/",
				" for the list of known (but not all possible) categories.",
				" Use an empty string to exclude results with unset category.",
				" Example:",
				" categoriesBlacklist:",
				" - 'remove channels with category A'",
				" - 'remove channels with category B'",
			),
		},
		"$.playlists[0].languagesFilter": []*yaml.Comment{
			yaml.HeadComment(
				"",
				" Only keep channels whose language equals any of these.",
				" Languages are 3-character lowercase strings, such as 'eng', 'rus', etc.",
				" Use an empty string to include results with unset language.",
				" Example:",
				" languagesFilter:",
				" - 'keep channels with language A'",
				" - 'keep channels with language B'",
			),
		},
		"$.playlists[0].languagesFilterStrict": []*yaml.Comment{
			yaml.HeadComment(
				"",
				" If true, only keep channels with languages that are in the filter and no others.",
			),
		},
		"$.playlists[0].languagesBlacklist": []*yaml.Comment{
			yaml.HeadComment(
				"",
				" Remove channels whose language equals any of these.",
				" Languages are 3-character lowercase strings, such as 'eng', 'rus', etc.",
				" Use an empty string to exclude results with unset language.",
				" Example:",
				" languagesBlacklist:",
				" - 'remove channels with language A'",
				" - 'remove channels with language B'",
			),
		},
		"$.playlists[0].countriesFilter": []*yaml.Comment{
			yaml.HeadComment(
				"",
				" Only keep channels whose country equals any of these.",
				" Countries are 2-character lowercase strings, such as 'us', 'ru', etc., and 'int' for international.",
				" Use an empty string to include results with unset country.",
				" Example:",
				" countriesFilter:",
				" - 'keep channels with country A'",
				" - 'keep channels with country B'",
			),
		},
		"$.playlists[0].countriesFilterStrict": []*yaml.Comment{
			yaml.HeadComment(
				"",
				" If true, only keep channels with countries that are in the filter and no others.",
			),
		},
		"$.playlists[0].countriesBlacklist": []*yaml.Comment{
			yaml.HeadComment(
				"",
				" Remove channels whose country equals any of these.",
				" Countries are 2-character lowercase strings, such as 'us', 'ru', etc., and 'int' for international.",
				" Use an empty string to exclude results with unset country.",
				" Example:",
				" countriesBlacklist:",
				" - 'remove channels with country A'",
				" - 'remove channels with country B'",
			),
		},
		"$.playlists[0].statusFilter": []*yaml.Comment{
			yaml.HeadComment(
				"",
				" Only keep channels whose status equals any of these.",
				" Can be 1 (no guarantee that the channel is working) or 2 (the channel is available).",
				" Example:",
				" statusFilter:",
				" - 1",
				" - 2",
			),
		},
		"$.playlists[0].availabilityThreshold": []*yaml.Comment{
			yaml.HeadComment(
				"",
				" Only keep channels whose availability is equal to or greater than this.",
				" Can be between 0.0 (zero availability) and 1.0 (full availability).",
				" The lower this value is, the fewer channels get removed.",
			),
		},
		"$.playlists[0].availabilityUpdatedThreshold": []*yaml.Comment{
			yaml.HeadComment(
				"",
				" Only keep channels whose availability was updated no longer ago than this.",
				" The lower this value is, the more channels get removed.",
			),
		},
		"$.playlists[0].removeDeadSources": []*yaml.Comment{
			yaml.HeadComment(
				"",
				" Remove sources that do not respond with any content.",
			),
		},
		"$.playlists[0].useMpegTsAnalyzer": []*yaml.Comment{
			yaml.HeadComment(
				"",
				" Try to read TS packets when removing dead sources.",
			),
		},
		"$.playlists[0].checkRespTimeout": []*yaml.Comment{
			yaml.HeadComment(
				"",
				" Timeout for reading the Ace Stream Engine response when removing dead sources.",
			),
		},
		"$.playlists[0].removeDeadLinkTemplate": []*yaml.Comment{
			yaml.HeadComment(
				"",
				" Template of the link to check when removing dead sources.",
				" Available variables are:",
				" {{.Infohash}}",
				" {{.EngineAddr}}",
			),
		},
		"$.playlists[0].removeDeadWorkers": []*yaml.Comment{
			yaml.HeadComment(
				"",
				" Number of simultaneous availability checks when removing dead sources.",
				" Do not set above 1 if using the default Ace Stream Engine without a proxy.",
				" If using a proxy, change `removeDeadLinkTemplate` accordingly.",
			),
		},
		"$.playlists[0].contentIdWorkers": []*yaml.Comment{
			yaml.HeadComment(
				"",
				" Number of simultaneous Content ID lookups for this playlist.",
				" Used only when entryTemplate references .ContentID.",
				" Higher values are faster but may hit Ace Stream rate limits.",
				" Must be greater than 0.",
			),
		},
		"$.playlists[1]": []*yaml.Comment{
			yaml.HeadComment(
				"",
				" HLS format, only keep 'tv', 'music' and empty categories.",
				" Change category 'tv' to 'television' and empty category to 'unknown'.",
			),
		},
		"$.playlists[2]": []*yaml.Comment{
			yaml.HeadComment(
				"",
				" https://github.com/pepsik-kiev/HTTPAceProxy format, all but erotic channels.",
			),
		},
	}

	return cfg, commentMap
}
