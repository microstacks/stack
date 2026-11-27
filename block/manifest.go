// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package block

import (
	"strings"
)

const (
	IMAGE   = "com.microstacks.block.image.name"
	VERSION = "com.microstacks.block.image.version"
)

// Artifact represents a reference to a container image
type Artifact interface {
	Template         // Artifact is also a Template
	String() string  // Returns "name:version"
	artifact() Image // Internal method to get Image
}

// Image is a lightweight reference to a container image (no Docker inspection)
type Image struct {
	Name    string
	Version string
}

// String returns the image as "name:version"
func (image Image) String() string {
	if image.Name == "" {
		return ""
	}
	result := image.Name
	if image.Version != "" {
		result += ":" + image.Version
	}
	return result
}

// Apply sets the image reference without inspecting Docker metadata.
func (image Image) Apply(target Block) (Block, error) {
	target.spec().Image = image
	target.spec().Artifact = image
	return target, nil
}

// artifact returns self (implements Artifact interface)
func (image Image) artifact() Image {
	return image
}

// From parses an image string "name:version" into an Image artifact
func From(image string) Image {
	parts := strings.Split(image, ":")
	name := parts[0]
	version := "latest"
	if len(parts) > 1 && parts[1] != "" {
		version = parts[1]
	}
	return Image{Name: name, Version: version}
}
