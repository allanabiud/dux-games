package compat

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"
	"time"
)

const (
	githubAPI     = "https://api.github.com"
	releasesShown = 12
	releasesFresh = 10 * time.Minute
	apiLimit      = 30 * time.Second
	maxAPIAnswer  = 16 << 20
)

// projects are where Proton builds come from, the one to recommend first.
var projects = []struct{ name, repo string }{
	{"GE-Proton", "GloriousEggroll/proton-ge-custom"},
	{"UMU-Proton", "Open-Wine-Components/umu-proton"},
}

// Build is a Proton build that can be downloaded.
type Build struct {
	Name    string `json:"name"`
	Project string `json:"project"`
	Size    int64  `json:"size"`
	// Newest is set for the latest build of its project.
	Newest bool `json:"newest"`

	url, sha256 string
}

type asset struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	URL    string `json:"browser_download_url"`
	Digest string `json:"digest"`
}

type release struct {
	Tag        string  `json:"tag_name"`
	Prerelease bool    `json:"prerelease"`
	Assets     []asset `json:"assets"`
}

// fetchBuilds only lists builds that come with a checksum, since the download is checked against it.
func fetchBuilds(ctx context.Context, client *http.Client, api string) ([]Build, error) {
	ctx, cancel := context.WithTimeout(ctx, apiLimit)
	defer cancel()
	builds := []Build{}
	for _, project := range projects {
		var releases []release
		address := fmt.Sprintf("%s/repos/%s/releases?per_page=%d", api, project.repo, releasesShown)
		if err := getJSON(ctx, client, address, &releases); err != nil {
			return nil, err
		}
		newest := true
		for _, r := range releases {
			file, ok := archive(r.Assets, runtime.GOARCH)
			sum, hasSum := strings.CutPrefix(file.Digest, "sha256:")
			if !ok || !hasSum || r.Prerelease || !validName(r.Tag) {
				continue
			}
			builds = append(builds, Build{Name: r.Tag, Project: project.name, Size: file.Size, Newest: newest, url: file.URL, sha256: sum})
			newest = false
		}
	}
	return builds, nil
}

// archive picks the build for this processor. Names without one are for x86-64.
func archive(assets []asset, arch string) (asset, bool) {
	for _, a := range assets {
		isARM := strings.Contains(a.Name, "aarch64") || strings.Contains(a.Name, "arm64")
		if strings.HasSuffix(a.Name, ".tar.gz") && isARM == (arch == "arm64") {
			return a, true
		}
	}
	return asset{}, false
}

// validName keeps a name from the network from becoming a path.
func validName(name string) bool {
	return name != "" && !strings.HasPrefix(name, ".") && !strings.ContainsAny(name, "/\\\x00")
}

func getJSON(ctx context.Context, client *http.Client, address string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("cannot reach GitHub: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusForbidden, http.StatusTooManyRequests:
		return fmt.Errorf("GitHub wants fewer requests, try again in an hour")
	default:
		return fmt.Errorf("GitHub answered %s", resp.Status)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, maxAPIAnswer)).Decode(out)
}
