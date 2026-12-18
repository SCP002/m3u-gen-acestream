package acestream

import (
	"context"
	"io"
	"net/http"
	"net/url"

	"github.com/cockroachdb/errors"
	"github.com/goccy/go-json"
)

type contentIDResp struct {
	Result struct {
		ContentID string `json:"content_id"`
	} `json:"result"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// GetContentID returns the Content ID for `infohash` using the engine API.
func (e Engine) GetContentID(ctx context.Context, infohash string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, contentIDRequestTimeout)
	defer cancel()

	params := url.Values{}
	params.Set("api_version", "3")
	params.Set("method", "get_content_id")
	params.Set("infohash", infohash)
	u := url.URL{Scheme: "http", Host: e.addr, Path: "/server/api", RawQuery: params.Encode()}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", errors.Wrap(err, "Create get_content_id request")
	}
	resp, err := e.httpClient.Do(req)
	if err != nil {
		return "", errors.Wrap(err, "Send get_content_id request")
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", errors.Wrap(err, "Read get_content_id response body")
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return "", errors.Newf("get_content_id response status %v", resp.Status)
	}

	var out contentIDResp
	if err := json.Unmarshal(body, &out); err != nil {
		return "", errors.Wrap(err, "Decode get_content_id response body as JSON")
	}
	if out.Error != nil {
		return "", errors.Newf("Engine get_content_id error: %s", out.Error.Message)
	}
	if out.Result.ContentID == "" {
		return "", errors.New("Engine get_content_id returned empty Content ID")
	}
	return out.Result.ContentID, nil
}
