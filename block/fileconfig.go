// Copyright 2026 Infranet Technologies, PBC
// SPDX-License-Identifier: BUSL-1.1

package block

import (
	"fmt"
	"path"
	"strings"
)

// MaxConfigBytes is the Docker Swarm limit for a config payload.
const MaxConfigBytes = 500 * 1024

// FileConfig mounts a non-secret file from the stack source, read-only.
type FileConfig struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Data   []byte `json:"-"`
}

func (config FileConfig) Validate() error {
	source := config.Source
	if source == "" || strings.HasPrefix(source, "/") || strings.ContainsAny(source, "\\:?#\x00") {
		return fmt.Errorf("config source must be a repository-relative file path")
	}
	target := config.Target
	if !path.IsAbs(target) || path.Clean(target) != target || target == "/" || strings.ContainsAny(target, "\\\x00") {
		return fmt.Errorf("config target must be an absolute, clean container file path")
	}
	return nil
}

func (config FileConfig) Apply(target Block) (Block, error) {
	if err := config.Validate(); err != nil {
		return target, err
	}
	for _, existing := range target.spec().Configs {
		if existing.Target == config.Target {
			return target, fmt.Errorf("duplicate config target %q", config.Target)
		}
	}
	for _, volume := range target.spec().Volumes {
		if path.Clean(volume.Target) == config.Target {
			return target, fmt.Errorf("config target %q is already mounted as a volume", config.Target)
		}
	}
	target.spec().Configs = append(target.spec().Configs, config)
	return target, nil
}
