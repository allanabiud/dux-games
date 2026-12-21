// Package sgdb is a small client for the SteamGridDB v2 API.
package sgdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultBase  = "https://www.steamgriddb.com/api/v2"
	maxJSON      = 8 << 20
	maxImage     = 40 << 20
	assetDomain  = "steamgriddb.com"
	requestLimit = 60 * time.Second
)

var (
	ErrNoKey  = errors.New("add a SteamGridDB API key in the settings first")
	ErrBadKey = errors.New("SteamGridDB rejected the API key")
)

// Kinds are the artwork types, in the order they are fetched.
var Kinds = []string{"grid", "hero", "logo", "icon"}

var endpoints = map[string]struct {
	path  string
	query url.Values
}{
	"grid": {"grids", url.Values{"dimensions": {"600x900,342x482,660x930"}, "mimes": {"image/png,image/jpeg"}}},
	"hero": {"heroes", url.Values{"mimes": {"image/png,image/jpeg"}}},
	"logo": {"logos", url.Values{"mimes": {"image/png"}}},
	"icon": {"icons", url.Values{"mimes": {"image/png"}}},
}

type Match struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	ReleaseDate int64  `json:"release_date"`
	Verified    bool   `json:"verified"`
}

type Image struct {
	ID     int    `json:"id"`
	URL    string `json:"url"`
	Thumb  string `json:"thumb"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Style  string `json:"style"`
}

type Client struct {
	Base string
	Key  string
	HTTP *http.Client
	// AllowHost decides where images may be downloaded from.
	AllowHost func(host string) bool
}

func New(key string) *Client {
	return &Client{
		Base:      DefaultBase,
		Key:       key,
		HTTP:      &http.Client{Timeout: requestLimit},
		AllowHost: func(host string) bool { return host == assetDomain || strings.HasSuffix(host, "."+assetDomain) },
	}
}

func (c *Client) Search(ctx context.Context, term string) ([]Match, error) {
	matches := []Match{}
	err := c.get(ctx, "/search/autocomplete/"+url.PathEscape(strings.TrimSpace(term)), nil, &matches)
	return matches, err
}

func (c *Client) Images(ctx context.Context, kind string, gameID int) ([]Image, error) {
	endpoint, ok := endpoints[kind]
	if !ok {
		return nil, fmt.Errorf("unknown artwork type %q", kind)
	}
	query := url.Values{"types": {"static"}, "nsfw": {"false"}, "humor": {"false"}}
	for key, value := range endpoint.query {
		query[key] = value
	}
	images := []Image{}
	err := c.get(ctx, "/"+endpoint.path+"/game/"+strconv.Itoa(gameID), query, &images)
	return images, err
}

// Download returns the image and the file extension its content calls for.
func (c *Client) Download(ctx context.Context, raw string) ([]byte, string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, "", err
	}
	if !c.AllowHost(u.Hostname()) {
		return nil, "", fmt.Errorf("refusing to download artwork from %q", u.Hostname())
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, "", err
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("artwork download failed: %s", res.Status)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxImage+1))
	if err != nil {
		return nil, "", err
	}
	if len(data) > maxImage {
		return nil, "", errors.New("the artwork is too large")
	}
	if ext := ImageExt(data); ext != "" {
		return data, ext, nil
	}
	return nil, "", errors.New("the download is not an image")
}

// ImageExt is the extension of the image types that artwork can have, or empty for anything else.
func ImageExt(data []byte) string {
	switch http.DetectContentType(data) {
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	case "image/webp":
		return ".webp"
	}
	return ""
}

func (c *Client) get(ctx context.Context, path string, query url.Values, out any) error {
	if c.Key == "" {
		return ErrNoKey
	}
	target := c.Base + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Key)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("cannot reach SteamGridDB: %w", err)
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
		return ErrBadKey
	case res.StatusCode == http.StatusNotFound:
		return nil
	case res.StatusCode != http.StatusOK:
		return fmt.Errorf("SteamGridDB answered %s", res.Status)
	}
	var body struct {
		Success bool            `json:"success"`
		Data    json.RawMessage `json:"data"`
		Errors  []string        `json:"errors"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxJSON)).Decode(&body); err != nil {
		return fmt.Errorf("SteamGridDB sent an unreadable answer: %w", err)
	}
	if !body.Success {
		return fmt.Errorf("SteamGridDB: %s", strings.Join(body.Errors, ", "))
	}
	return json.Unmarshal(body.Data, out)
}
