// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

// Package image resolves image configuration into Block Stack defaults.
package image

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strings"

	"github.com/distribution/reference"
	"github.com/docker/docker/api/types/container"
	"github.com/microstacks/stack/block"
	"github.com/microstacks/stack/docker"
)

// Defaults holds the templates and declared volumes from an image configuration.
type Defaults struct {
	Templates []block.Template
	Volumes   []block.Volume
}

// Metadata reads the image configuration from a local cache or an OCI registry.
func Metadata(image block.Image, endpoints ...string) (Defaults, error) {
	reference := image.String()
	for _, endpoint := range endpoints {
		client, err := docker.Client(endpoint)
		if err != nil {
			continue
		}
		metadata, _, err := client.ImageInspectWithRaw(context.Background(), reference)
		_ = client.Close()
		if err == nil {
			return defaults(metadata.Config), nil
		}
	}
	config, err := remote(reference)
	if err != nil {
		return Defaults{}, err
	}
	return defaults(config), nil
}

func defaults(config *container.Config) Defaults {
	if config == nil {
		return Defaults{}
	}
	return Defaults{Templates: extract(config), Volumes: volumes(config)}
}

func extract(config *container.Config) []block.Template {
	var templates []block.Template
	if config == nil {
		return templates
	}

	templates = append(templates, block.Execute{
		Command: config.Entrypoint,
		Args:    config.Cmd,
	})

	for port := range config.ExposedPorts {
		value := port.Int()
		if value < 0 || value > 65535 {
			continue
		}
		templates = append(templates, block.Endpoint{Port: uint16(value), Protocol: port.Proto()})
	}

	for _, env := range config.Env {
		parsed, ok := block.Env{}.Parse(env)
		if !ok {
			continue
		}
		templates = append(templates, parsed)
	}

	for key, value := range config.Labels {
		templates = append(templates, block.Label{Key: key, Value: value})
	}

	return templates
}

func volumes(config *container.Config) []block.Volume {
	var volumes []block.Volume
	if config == nil {
		return volumes
	}
	for target := range config.Volumes {
		volumes = append(volumes, block.Volume{
			Type:   block.Mount.Volume,
			Source: "",
			Target: target,
		})
	}
	return volumes
}

func remote(image string) (*container.Config, error) {
	target, err := locate(image)
	if err != nil {
		return nil, err
	}

	client := &http.Client{}
	token := ""
	body, err := request(client, target.manifest(target.ref), target.repository, accept, token)
	if challenge, ok := err.(challenge); ok {
		token, err = authenticate(client, challenge, target.repository)
		if err != nil {
			return nil, err
		}
		body, err = request(client, target.manifest(target.ref), target.repository, accept, token)
	}
	if err != nil {
		return nil, err
	}

	descriptor, err := configuration(client, target, body, token)
	if err != nil {
		return nil, err
	}

	body, err = request(client, target.blob(descriptor.Digest), target.repository, "", token)
	if err != nil {
		return nil, err
	}

	var payload config
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	if payload.Config == nil {
		return &container.Config{}, nil
	}
	return payload.Config, nil
}

type registry struct {
	registry   string
	repository string
	ref        string
}

func locate(image string) (registry, error) {
	named, err := reference.ParseNormalizedNamed(image)
	if err != nil {
		return registry{}, err
	}
	named = reference.TagNameOnly(named)

	ref := "latest"
	if tagged, ok := named.(reference.NamedTagged); ok {
		ref = tagged.Tag()
	}
	if canonical, ok := named.(reference.Canonical); ok {
		ref = canonical.Digest().String()
	}

	host := reference.Domain(named)
	if host == "docker.io" || host == "index.docker.io" {
		host = "registry-1.docker.io"
	}

	return registry{
		registry:   host,
		repository: reference.Path(named),
		ref:        ref,
	}, nil
}

func (target registry) manifest(ref string) string {
	return fmt.Sprintf("https://%s/v2/%s/manifests/%s", target.registry, target.repository, url.PathEscape(ref))
}

func (target registry) blob(digest string) string {
	return fmt.Sprintf("https://%s/v2/%s/blobs/%s", target.registry, target.repository, url.PathEscape(digest))
}

type challenge map[string]string

type descriptor struct {
	MediaType string  `json:"mediaType"`
	Digest    string  `json:"digest"`
	Target    *target `json:"platform,omitempty"`
}

type target struct {
	Architecture string `json:"architecture"`
	OS           string `json:"os"`
	Variant      string `json:"variant,omitempty"`
}

type document struct {
	MediaType string       `json:"mediaType"`
	Manifests []descriptor `json:"manifests,omitempty"`
	Config    descriptor   `json:"config,omitempty"`
}

type config struct {
	Config *container.Config `json:"config"`
}

var accept = strings.Join([]string{
	"application/vnd.oci.image.index.v1+json",
	"application/vnd.docker.distribution.manifest.list.v2+json",
	"application/vnd.oci.image.manifest.v1+json",
	"application/vnd.docker.distribution.manifest.v2+json",
}, ", ")

func (challenge challenge) Error() string {
	return "registry authentication required"
}

func request(client *http.Client, address string, repository string, accept string, token string) ([]byte, error) {
	request, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	if accept != "" {
		request.Header.Set("Accept", accept)
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}

	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	if response.StatusCode == http.StatusUnauthorized {
		challenge := parse(response.Header.Get("WWW-Authenticate"))
		if challenge["scope"] == "" {
			challenge["scope"] = "repository:" + repository + ":pull"
		}
		return nil, challenge
	}

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("registry request failed: %s", response.Status)
	}

	return io.ReadAll(response.Body)
}

func authenticate(client *http.Client, challenge challenge, repository string) (string, error) {
	realm := challenge["realm"]
	if realm == "" {
		return "", fmt.Errorf("registry authentication challenge missing realm")
	}

	values := url.Values{}
	if service := challenge["service"]; service != "" {
		values.Set("service", service)
	}
	scope := challenge["scope"]
	if scope == "" {
		scope = "repository:" + repository + ":pull"
	}
	values.Set("scope", scope)

	address := realm
	if strings.Contains(address, "?") {
		address += "&" + values.Encode()
	} else {
		address += "?" + values.Encode()
	}

	response, err := client.Get(address)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", fmt.Errorf("registry authentication failed: %s", response.Status)
	}

	var payload struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return "", err
	}
	if payload.Token != "" {
		return payload.Token, nil
	}
	if payload.AccessToken != "" {
		return payload.AccessToken, nil
	}
	return "", fmt.Errorf("registry authentication returned no token")
}

func configuration(client *http.Client, target registry, body []byte, token string) (descriptor, error) {
	var document document
	if err := json.Unmarshal(body, &document); err != nil {
		return descriptor{}, err
	}

	if len(document.Manifests) > 0 {
		selected, err := choose(document.Manifests)
		if err != nil {
			return descriptor{}, err
		}
		body, err = request(client, target.manifest(selected.Digest), target.repository, accept, token)
		if err != nil {
			return descriptor{}, err
		}
		if err := json.Unmarshal(body, &document); err != nil {
			return descriptor{}, err
		}
	}

	if document.Config.Digest == "" {
		return descriptor{}, fmt.Errorf("registry manifest does not include an image config")
	}
	return document.Config, nil
}

func choose(manifests []descriptor) (descriptor, error) {
	system, architecture := prefer()
	for _, manifest := range manifests {
		if manifest.Target == nil {
			continue
		}
		if manifest.Target.OS == system && manifest.Target.Architecture == architecture {
			return manifest, nil
		}
	}
	for _, manifest := range manifests {
		if manifest.Target != nil && manifest.Target.OS == system {
			return manifest, nil
		}
	}
	if len(manifests) == 0 {
		return descriptor{}, fmt.Errorf("registry manifest list is empty")
	}
	return manifests[0], nil
}

func prefer() (string, string) {
	if platform := os.Getenv("DOCKER_DEFAULT_PLATFORM"); platform != "" {
		parts := strings.Split(platform, "/")
		if len(parts) >= 2 {
			return parts[0], parts[1]
		}
	}
	if runtime.GOOS == "linux" {
		return runtime.GOOS, runtime.GOARCH
	}
	return "linux", "amd64"
}

func parse(header string) challenge {
	result := challenge{}
	header = strings.TrimSpace(header)
	if !strings.HasPrefix(strings.ToLower(header), "bearer ") {
		return result
	}
	header = strings.TrimSpace(header[len("Bearer "):])

	for _, part := range split(header) {
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		result[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), `"`)
	}
	return result
}

func split(header string) []string {
	var parts []string
	start := 0
	quoted := false
	for index, char := range header {
		switch char {
		case '"':
			quoted = !quoted
		case ',':
			if !quoted {
				parts = append(parts, strings.TrimSpace(header[start:index]))
				start = index + 1
			}
		}
	}
	parts = append(parts, strings.TrimSpace(header[start:]))
	return parts
}
