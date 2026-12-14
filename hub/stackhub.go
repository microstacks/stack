// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package hub

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

const stackHubHost = "stackhub.cloud"
const stackHubDeployMediaType = "application/vnd.stackhub.deploy+json"

var stackHubAPI = stackHub{endpoint: "https://" + stackHubHost, client: githubAPI.client}

var (
	stackHubOwner = regexp.MustCompile("^[a-zA-Z0-9-]{1,39}$")
	stackHubSlug  = regexp.MustCompile("^[a-z0-9_-]{1,100}$")
)

type stackHub struct {
	endpoint string
	client   *http.Client
	deploy   bool
}

func (catalog stackHub) resolve(address string) (reference, bool, error) {
	value := strings.TrimSpace(address)
	host, _, _ := strings.Cut(value, "/")
	if strings.EqualFold(host, stackHubHost) && host != value {
		value = "https://" + value
	}
	parsed, err := url.Parse(value)
	if err != nil || !strings.EqualFold(parsed.Hostname(), stackHubHost) {
		return reference{}, false, nil
	}
	owner, slug, found := strings.Cut(strings.TrimSuffix(strings.TrimPrefix(parsed.Path, "/"), "/"), "/")
	if !found || parsed.Scheme != "https" || parsed.Port() != "" || parsed.User != nil ||
		parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" ||
		!stackHubOwner.MatchString(owner) || !stackHubSlug.MatchString(slug) {
		return reference{}, true, fmt.Errorf("expected a public StackHub listing (stackhub.cloud/owner/stack)")
	}
	accept := "application/json"
	if catalog.deploy {
		accept = stackHubDeployMediaType
	}
	payload, err := readRemote(catalog.client, "StackHub", catalog.endpoint+"/api/stacks/by-path/"+owner+"/"+slug+"/deployment", accept)
	if err != nil {
		return reference{}, true, err
	}
	var source struct {
		Owner  string `json:"owner"`
		Repo   string `json:"repo"`
		Commit string `json:"commit"`
	}
	if err := json.Unmarshal(payload, &source); err != nil {
		return reference{}, true, fmt.Errorf("decode StackHub deployment source: %w", err)
	}
	if !stackHubOwner.MatchString(source.Owner) || !valid(source.Repo) || !sha(source.Commit) {
		return reference{}, true, fmt.Errorf("StackHub deployment source must specify a GitHub repository and full commit SHA")
	}
	return reference{owner: source.Owner, name: source.Repo, revision: strings.ToLower(source.Commit)}, true, nil
}
