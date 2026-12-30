// Copyright 2026 Infranet Technologies, PBC
// SPDX-License-Identifier: BUSL-1.1

package hub

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"github.com/microstacks/stack/block"
	"github.com/microstacks/stack/pack"
)

func readManifest(files contents, name string) (pack.File, error) {
	file, err := files.Read(name)
	if err != nil {
		return pack.File{}, err
	}
	return loadConfigs(files, name, file)
}

func loadConfigs(files contents, name string, file pack.File) (pack.File, error) {
	targets := make(map[string]bool, len(file.Configs))
	for index, config := range file.Configs {
		if err := config.Validate(); err != nil {
			return pack.File{}, fmt.Errorf("config in %s: %w", name, err)
		}
		if targets[config.Target] {
			return pack.File{}, fmt.Errorf("duplicate config target %q in %s", config.Target, name)
		}
		targets[config.Target] = true
		destination := path.Join(path.Dir(name), config.Source)
		if destination == "." || !fs.ValidPath(destination) {
			return pack.File{}, fmt.Errorf("config %q in %s leaves the stack repository or does not name a file", config.Source, name)
		}
		data, err := files.ReadConfig(destination)
		if err != nil {
			return pack.File{}, fmt.Errorf("read config %q in %s: %w", config.Source, name, err)
		}
		file.Configs[index].Data = data
	}
	return file, nil
}

func (folder filesystem) ReadConfig(name string) ([]byte, error) {
	root, err := os.OpenRoot(string(folder))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	// Check before opening so a named pipe or device cannot block the reader.
	name = filepath.FromSlash(name)
	info, err := root.Stat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular file")
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, block.MaxConfigBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > block.MaxConfigBytes {
		return nil, fmt.Errorf("exceeds the %d byte config limit", block.MaxConfigBytes)
	}
	return data, nil
}
