package compat

import (
	"context"
	"encoding/json"
	"errors"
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

// project is where Proton builds come from. prefix starts the names of its builds, and format is the archive it
// offers them in.
type project struct{ name, repo, prefix, format string }

// projects, the one to recommend first.
var projects = []project{
	{"GE-Proton", "GloriousEggroll/proton-ge-custom", "GE-Proton", gzipTar},
	{"Proton-CachyOS", "CachyOS/proton-cachyos", "proton-cachyos-", xzTar},
}

// format is how the build is packed. Builds of projects no longer offered were in gzip too.
func (b Build) format() string {
	for _, p := range projects {
		if p.name == b.Project {
			return p.format
		}
	}
	return gzipTar
}

// ProjectOf tells which project a build is from by its name, or empty when it is from none of them.
func ProjectOf(name string) string {
	for _, p := range projects {
		if strings.HasPrefix(strings.ToLower(name), strings.ToLower(p.prefix)) {
			return p.name
		}
	}
	return ""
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
			file, ok := archive(r.Assets, runtime.GOARCH, project.format)
			sum, hasSum := strings.CutPrefix(file.Digest, "sha256:")
			name := buildName(project, r.Tag)
			if !ok || !hasSum || r.Prerelease || !validName(name) {
				continue
			}
			builds = append(builds, Build{Name: name, Project: project.name, Size: file.Size, Newest: newest, url: file.URL, sha256: sum})
			newest = false
		}
	}
	return builds, nil
}

// buildName is what the build's folder is called. Proton-CachyOS tags its releases cachyos-11.0-20261204-slr.
func buildName(p project, tag string) string {
	if strings.HasPrefix(tag, p.prefix) {
		return tag
	}
	return "proton-" + tag
}

// archive picks the build for this processor. Names without one are for x86-64, and those with a variant such as
// x86_64_v3 or llvm need more of the processor or are less tried.
func archive(assets []asset, arch, format string) (asset, bool) {
	for _, a := range assets {
		isARM := strings.Contains(a.Name, "aarch64") || strings.Contains(a.Name, "arm64")
		var fits bool
		switch {
		case !strings.HasSuffix(a.Name, format):
		case arch == "arm64":
			fits = isARM
		case isARM:
		case strings.Contains(a.Name, "x86_64"):
			fits = strings.HasSuffix(a.Name, "x86_64"+format)
		default:
			fits = true
		}
		if fits {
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
		return errors.New("GitHub wants fewer requests, try again in an hour")
	default:
		return fmt.Errorf("GitHub answered %s", resp.Status)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, maxAPIAnswer)).Decode(out)
}
