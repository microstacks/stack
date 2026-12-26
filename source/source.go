// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package source

import (
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
)

const (
	Auto   = "auto"
	Image  = "image"
	Local  = "local"
	Remote = "remote"
	Label  = "com.microstacks.block.source"
)

type Source struct {
	Type  string
	Value string
}

func Parse(value string) (Source, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return Source{}, fmt.Errorf("source is required")
	}
	prefix := Image + "://"
	if strings.HasPrefix(value, prefix) {
		value = strings.TrimPrefix(value, prefix)
		if value == "" {
			return Source{}, fmt.Errorf("%s source is required", Image)
		}
		return Source{Type: Image, Value: value}, nil
	}
	if strings.HasPrefix(value, "https://") {
		parsed, err := url.Parse(value)
		if err != nil || parsed.Host == "" || strings.Trim(parsed.Path, "/") == "" {
			return Source{}, fmt.Errorf("invalid HTTPS Block Stack reference %q", value)
		}
		return Source{Type: Remote, Value: value}, nil
	}
	if strings.HasPrefix(value, "file://") {
		parsed, err := url.Parse(value)
		if err != nil || parsed.Path == "" || parsed.RawQuery != "" || parsed.Fragment != "" {
			return Source{}, fmt.Errorf("invalid file Block Stack reference %q", value)
		}
		if parsed.Host != "" && parsed.Host != "localhost" {
			return Source{}, fmt.Errorf("file Block Stack host must be local: %s", parsed.Host)
		}
		return Source{Type: Local, Value: value}, nil
	}
	if value == "." || value == ".." || filepath.IsAbs(value) || strings.HasPrefix(value, "./") || strings.HasPrefix(value, "../") {
		return Source{Type: Local, Value: value}, nil
	}
	if strings.Contains(value, "://") {
		kind, _, _ := strings.Cut(value, "://")
		return Source{}, fmt.Errorf("unsupported source type %q", kind)
	}
	return Source{Type: Auto, Value: value}, nil
}

func (current Source) Linked(destinations ...string) bool {
	switch current.Type {
	case Local, Remote:
		return true
	case Image:
		return false
	}
	stack := root(current.Value)
	if stack == "" || len(destinations) == 0 {
		return false
	}
	for _, destination := range destinations {
		if root(destination) != stack {
			return false
		}
	}
	return true
}

func (current Source) Location(bases ...string) (string, error) {
	if current.Type != Local {
		return "", fmt.Errorf("source %s is not a filesystem Block Stack", current.Value)
	}
	value := current.Value
	if strings.HasPrefix(value, "file://") {
		parsed, err := url.Parse(value)
		if err != nil {
			return "", err
		}
		value, err = url.PathUnescape(parsed.Path)
		if err != nil {
			return "", err
		}
	}
	if !filepath.IsAbs(value) {
		base := "."
		if len(bases) > 0 && bases[0] != "" {
			base = bases[0]
		}
		value = filepath.Join(base, value)
	}
	location, err := filepath.Abs(value)
	if err != nil {
		return "", err
	}
	return filepath.Clean(location), nil
}

func (current Source) Rebase(origin string, targets ...string) (Source, error) {
	location, err := current.Location(origin)
	if err != nil {
		return Source{}, err
	}
	if filepath.IsAbs(current.Value) || strings.HasPrefix(current.Value, "file://") || len(targets) == 0 {
		return Source{Type: Local, Value: current.Value}, nil
	}
	reference, err := filepath.Rel(targets[0], location)
	if err != nil {
		return Source{}, err
	}
	if reference != "." && !strings.HasPrefix(reference, ".") {
		reference = "." + string(filepath.Separator) + reference
	}
	return Source{Type: Local, Value: filepath.ToSlash(reference)}, nil
}

func (current Source) Name() string {
	value := current.Value
	if (current.Type == Local && strings.HasPrefix(value, "file://")) || current.Type == Remote {
		if parsed, err := url.Parse(value); err == nil {
			value = parsed.Path
		}
	}
	return filepath.Base(filepath.Clean(value))
}

func root(value string) string {
	if strings.HasPrefix(value, "/") || strings.Contains(value, "://") {
		return ""
	}
	name, _, _ := strings.Cut(value, "/")
	return name
}
