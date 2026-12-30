// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package pack

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/microstacks/stack/block"
)

const (
	Stack  = ".stack"
	Block  = ".block"
	github = "com.microstacks.github"
)

type File struct {
	Version         int                `json:"version"`
	Type            string             `json:"type,omitempty"`
	Name            string             `json:"name,omitempty"`
	Path            string             `json:"path,omitempty"`
	Hash            string             `json:"hash,omitempty"`
	Github          string             `json:"github,omitempty"`
	Image           Image              `json:"image"`
	Command         []string           `json:"command,omitempty"`
	Args            []string           `json:"args,omitempty"`
	Env             []Env              `json:"env,omitempty"`
	Volumes         []Volume           `json:"volumes,omitempty"`
	Configs         []block.FileConfig `json:"configs,omitempty"`
	Endpoints       []Endpoint         `json:"endpoints,omitempty"`
	Labels          map[string]string  `json:"labels,omitempty"`
	ContainerLabels map[string]string  `json:"containerLabels,omitempty"`
	Link            string             `json:"link,omitempty"`
	Mode            string             `json:"mode,omitempty"`
	Rank            uint64             `json:"rank,omitempty"`
	Health          block.Health       `json:"health,omitempty"`
}

type Image struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type Env struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type Volume struct {
	Type     string `json:"type,omitempty"`
	Source   string `json:"source,omitempty"`
	Target   string `json:"target,omitempty"`
	ReadOnly bool   `json:"readOnly,omitempty"`
}

type Endpoint struct {
	Port     uint16 `json:"port"`
	Protocol string `json:"protocol"`
	Virtual  uint16 `json:"virtual,omitempty"`
}

func Encode(current block.Block) File {
	spec := current.Inspect()
	labels := map[string]string{}
	for key, value := range spec.Labels {
		if key == github || structural(key) || strings.HasPrefix(key, "traefik.") {
			continue
		}
		labels[key] = value
	}
	if len(labels) == 0 {
		labels = nil
	}

	file := File{
		Version:         1,
		Type:            spec.Type,
		Github:          spec.Labels[github],
		Image:           Image{Name: spec.Image.Name, Version: spec.Image.Version},
		Command:         spec.Command,
		Args:            arguments(spec.Args),
		Labels:          labels,
		ContainerLabels: spec.ContainerLabels,
		Mode:            spec.Mode,
		Rank:            spec.Rank,
		Health:          spec.Health,
		Configs:         spec.Configs,
	}
	if spec.Type != block.GATEWAY {
		file.Name = spec.Name
		file.Path = spec.Path
		file.Hash = spec.Hash
	}
	for _, entry := range spec.Envs {
		if generated(entry.Key) {
			continue
		}
		file.Env = append(file.Env, Env{Key: entry.Key, Value: entry.Value})
	}
	for _, entry := range spec.Volumes {
		file.Volumes = append(file.Volumes, Volume{Type: entry.Type, Source: entry.Source, Target: entry.Target, ReadOnly: entry.ReadOnly})
	}
	for _, entry := range spec.Endpoints {
		file.Endpoints = append(file.Endpoints, Endpoint{Port: entry.Port, Protocol: entry.Protocol, Virtual: entry.Virtual})
	}
	return file
}

func Read(name string) (File, error) {
	payload, err := os.ReadFile(name)
	if err != nil {
		return File{}, err
	}
	file, err := Decode(payload)
	if err != nil {
		return File{}, fmt.Errorf("decode %s: %w", name, err)
	}
	return file, nil
}

// Decode parses a Block Stack manifest.
func Decode(payload []byte) (File, error) {
	var file File
	if err := json.Unmarshal(payload, &file); err != nil {
		return File{}, err
	}
	if file.Version != 1 {
		return File{}, fmt.Errorf("unsupported block file version %d", file.Version)
	}
	return file, nil
}

func (file File) Templates() []block.Template {
	result := []block.Template{
		block.From(file.Image.String()),
		block.Kind(file.Type),
		block.Mode(file.Mode),
		block.Rank(file.Rank),
		file.Health,
	}
	for _, env := range file.Env {
		result = append(result, block.Env{Key: env.Key, Value: env.Value})
	}
	for _, volume := range file.Volumes {
		result = append(result, block.Volume{Type: volume.Type, Source: volume.Source, Target: volume.Target, ReadOnly: volume.ReadOnly})
	}
	for _, config := range file.Configs {
		result = append(result, config)
	}
	for _, endpoint := range file.Endpoints {
		result = append(result, block.Endpoint{Port: endpoint.Port, Protocol: endpoint.Protocol, Virtual: endpoint.Virtual})
	}
	if len(file.Command) > 0 || len(file.Args) > 0 {
		result = append(result, block.Execute{Command: file.Command, Args: file.Args})
	}
	for key, value := range file.Labels {
		if structural(key) {
			continue
		}
		result = append(result, block.Label{Key: key, Value: value})
	}
	for key, value := range file.ContainerLabels {
		result = append(result, block.ContainerLabel{Key: key, Value: value})
	}
	if file.Github != "" {
		result = append(result, block.Label{Key: github, Value: file.Github})
	}
	return result
}

func (image Image) String() string {
	if image.Version == "" {
		return image.Name
	}
	return image.Name + ":" + image.Version
}

func structural(key string) bool {
	switch key {
	case block.BLOCK, block.PATH, block.PARENT, block.TYPE, block.RANK, block.BRIDGE, block.STACK,
		block.LINK, block.COMMAND, block.ARGS, block.MODE:
		return true
	default:
		return false
	}
}

func generated(key string) bool {
	switch key {
	case "INSTANCE", "DOMAIN", block.TYPE, "com.microstacks.path", "DNS", "MICROSTACKS_SWARM_ENDPOINT",
		"BIND_DEVICE", "BIND_ADDRESS", "BIND_ADDR", "com.microstacks.bind.address",
		"com.microstacks.virtual.address", "MICROSTACKS_EDGE_ADDRESS", "com.microstacks.edge.address":
		return true
	default:
		return false
	}
}

func arguments(values []string) []string {
	var result []string
	for _, value := range values {
		if strings.HasPrefix(value, "--providers.swarm.endpoint=") ||
			strings.HasPrefix(value, "--providers.swarm.network=") ||
			strings.HasPrefix(value, "--providers.swarm.exposedbydefault=") {
			continue
		}
		result = append(result, value)
	}
	return result
}
