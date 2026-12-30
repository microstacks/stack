// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package hub

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/microstacks/stack/block"
	"github.com/microstacks/stack/pack"
)

const (
	githubEndpoint = "https://api.github.com"
	metadata       = "application/vnd.github+json"
	limit          = 8 << 20
)

var githubAPI = github{
	endpoint: githubEndpoint,
	raw:      "https://raw.githubusercontent.com",
	client: &http.Client{
		Timeout: 20 * time.Second,
		CheckRedirect: func(request *http.Request, previous []*http.Request) error {
			if request.URL.Scheme != "https" || request.URL.Host != previous[0].URL.Host || len(previous) >= 10 {
				return http.ErrUseLastResponse
			}
			return nil
		},
	},
}

var segment = regexp.MustCompile("^[a-zA-Z0-9_.-]+$")

type reference struct {
	owner    string
	name     string
	revision string
}

func remote(address string) (reference, bool, error) {
	value := strings.TrimSpace(address)
	if strings.HasPrefix(value, "github.com/") {
		value = "https://" + value
	} else if !strings.Contains(value, "://") {
		return reference{}, false, nil
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme != "https" || !strings.EqualFold(parsed.Host, "github.com") ||
		parsed.User != nil || parsed.Fragment != "" {
		return reference{}, false, fmt.Errorf("expected a GitHub repository (github.com/owner/repo)")
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) != 2 || !valid(parts[0]) {
		return reference{}, false, fmt.Errorf("expected a GitHub repository (github.com/owner/repo)")
	}
	name := strings.TrimSuffix(parts[1], ".git")
	if !valid(name) {
		return reference{}, false, fmt.Errorf("invalid GitHub repository name")
	}
	query, err := url.ParseQuery(parsed.RawQuery)
	revision := query.Get("ref")
	if err != nil || (parsed.RawQuery != "" && (len(query) != 1 || len(query["ref"]) != 1 || !sha(revision))) {
		return reference{}, false, fmt.Errorf("GitHub ref must be a full commit SHA")
	}
	return reference{owner: parts[0], name: name, revision: strings.ToLower(revision)}, true, nil
}

func valid(value string) bool {
	return value != "." && value != ".." && segment.MatchString(value)
}

func sha(value string) bool {
	if len(value) != 40 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func (repository reference) path() string {
	return "/repos/" + repository.owner + "/" + repository.name
}

func (repository reference) location() string {
	return "https://github.com/" + repository.owner + "/" + repository.name + "?ref=" + repository.revision
}

type github struct {
	endpoint string
	raw      string
	client   *http.Client
}

type commit struct {
	SHA    string `json:"sha"`
	Commit struct {
		Tree struct {
			SHA string `json:"sha"`
		} `json:"tree"`
	} `json:"commit"`
}

func (api github) resolve(repository reference) (commit, error) {
	endpoint := repository.path() + "/commits"
	var selected commit
	if repository.revision == "" {
		var commits []commit
		if err := api.json(endpoint+"?per_page=1", &commits); err != nil {
			return commit{}, err
		}
		if len(commits) == 0 {
			return commit{}, fmt.Errorf("GitHub repository has no commits")
		}
		selected = commits[0]
	} else if err := api.json(endpoint+"/"+repository.revision, &selected); err != nil {
		return commit{}, err
	}
	if !sha(selected.SHA) || !sha(selected.Commit.Tree.SHA) ||
		(repository.revision != "" && !strings.EqualFold(repository.revision, selected.SHA)) {
		return commit{}, fmt.Errorf("GitHub returned an invalid commit or tree")
	}
	return selected, nil
}

func (api github) read(repository reference, name string, remote linkResolver) (Stack, error) {
	files, err := api.snapshot(repository)
	if err != nil {
		return Stack{}, err
	}
	return prepare(files, files.repository.location(), name, remote)
}

func (api github) snapshot(repository reference) (snapshot, error) {
	selected, err := api.resolve(repository)
	if err != nil {
		return snapshot{}, err
	}
	repository.revision = strings.ToLower(selected.SHA)
	var tree struct {
		Truncated bool `json:"truncated"`
		Entries   []struct {
			Path string `json:"path"`
			Type string `json:"type"`
			Mode string `json:"mode"`
		} `json:"tree"`
	}
	if err := api.json(repository.path()+"/git/trees/"+selected.Commit.Tree.SHA+"?recursive=1", &tree); err != nil {
		return snapshot{}, err
	}
	if tree.Truncated {
		return snapshot{}, fmt.Errorf("GitHub repository tree is too large to list completely")
	}
	files := snapshot{
		api: api, repository: repository,
		entries: map[string]bool{}, directories: map[string][]string{},
	}
	for _, entry := range tree.Entries {
		if !fs.ValidPath(entry.Path) {
			continue
		}
		files.entries[entry.Path] = entry.Type == "blob" && (entry.Mode == "100644" || entry.Mode == "100755")
		if entry.Path != pack.Stack && path.Base(entry.Path) != pack.Block {
			continue
		}
		folder := path.Dir(entry.Path)
		if folder != "." {
			parent := path.Dir(folder)
			files.directories[parent] = append(files.directories[parent], path.Base(folder))
		}
	}
	return files, nil
}

type snapshot struct {
	api         github
	repository  reference
	entries     map[string]bool
	directories map[string][]string
}

func (files snapshot) Read(name string) (pack.File, error) {
	payload, err := files.readFile(name, "manifest", limit)
	if err != nil {
		return pack.File{}, err
	}
	file, err := pack.Decode(payload)
	if err != nil {
		return pack.File{}, fmt.Errorf("decode %s: %w", name, err)
	}
	return file, nil
}

func (files snapshot) ReadConfig(name string) ([]byte, error) {
	return files.readFile(name, "config", block.MaxConfigBytes)
}

func (files snapshot) readFile(name, kind string, maxBytes int64) ([]byte, error) {
	regular, found := files.entries[name]
	if !found {
		return nil, &fs.PathError{Op: "read", Path: name, Err: fs.ErrNotExist}
	}
	if !regular {
		return nil, fmt.Errorf("GitHub %s %s is not a regular file", kind, name)
	}
	segments := strings.Split(name, "/")
	for index, segment := range segments {
		segments[index] = url.PathEscape(segment)
	}
	repository := files.repository
	address := files.api.raw + "/" + repository.owner + "/" + repository.name + "/" +
		repository.revision + "/" + strings.Join(segments, "/")
	request, err := remoteRequest(address, "")
	if err != nil {
		return nil, err
	}
	return readResponseLimit(files.api.client, "GitHub", request, maxBytes)
}

func (files snapshot) Directories(name string) ([]string, error) {
	return files.directories[name], nil
}

func (api github) json(endpoint string, value any) error {
	request, err := remoteRequest(api.endpoint+endpoint, metadata)
	if err != nil {
		return err
	}
	// Send credentials only to the GitHub REST API, never to raw files or StackHub.
	if api.endpoint == githubEndpoint {
		if token := strings.TrimSpace(os.Getenv("MICROSTACKS_GITHUB_TOKEN")); token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
	}
	payload, err := readResponse(api.client, "GitHub", request)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(payload, value); err != nil {
		return fmt.Errorf("decode GitHub response for %s: %w", endpoint, err)
	}
	return nil
}

func (api github) get(address, accept string) ([]byte, error) {
	return readRemote(api.client, "GitHub", address, accept)
}

func readRemote(client *http.Client, source, address, accept string) ([]byte, error) {
	request, err := remoteRequest(address, accept)
	if err != nil {
		return nil, err
	}
	return readResponse(client, source, request)
}

func remoteRequest(address, accept string) (*http.Request, error) {
	request, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	if accept != "" {
		request.Header.Set("Accept", accept)
	}
	return request, nil
}

func readResponse(client *http.Client, source string, request *http.Request) ([]byte, error) {
	return readResponseLimit(client, source, request, limit)
}

func readResponseLimit(client *http.Client, source string, request *http.Request, maxBytes int64) ([]byte, error) {
	address := request.URL.String()
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("request %s: %w", source, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		if source == "GitHub" && (response.StatusCode == http.StatusForbidden || response.StatusCode == http.StatusTooManyRequests) {
			if response.Header.Get("X-RateLimit-Remaining") == "0" {
				return nil, fmt.Errorf("GitHub %s: %s (API rate limit exhausted; reset epoch %s)", address, response.Status, response.Header.Get("X-RateLimit-Reset"))
			}
			if retry := response.Header.Get("Retry-After"); retry != "" {
				return nil, fmt.Errorf("GitHub %s: %s (retry after %s)", address, response.Status, retry)
			}
		}
		return nil, fmt.Errorf("%s %s: %s", source, address, response.Status)
	}
	payload, err := io.ReadAll(io.LimitReader(response.Body, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read %s %s: %w", source, address, err)
	}
	if int64(len(payload)) > maxBytes {
		return nil, fmt.Errorf("%s response for %s exceeds size limit", source, address)
	}
	return payload, nil
}
