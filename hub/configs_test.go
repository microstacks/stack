// Copyright 2026 Infranet Technologies, PBC
// SPDX-License-Identifier: BUSL-1.1

package hub

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/microstacks/stack/block"
	"github.com/microstacks/stack/pack"
)

func TestConfigSourcesStayInsideStack(t *testing.T) {
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "good.json"), []byte("{}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "big.txt"), make([]byte, block.MaxConfigBytes+1), 0600); err != nil {
		t.Fatal(err)
	}
	external := filepath.Join(t.TempDir(), "external")
	if err := os.WriteFile(external, nil, 0600); err != nil {
		t.Fatal(err)
	}
	symlink := os.Symlink(external, filepath.Join(repo, "outside"))
	for source, want := range map[string]string{
		"./good.json": "", "../good.json": "", "../../good.json": "leaves",
		"https://example.test/good.json": "relative", "/etc/hosts": "relative",
		"../missing": "read config", "../big.txt": "exceeds", "../outside": "read config",
	} {
		t.Run(source, func(t *testing.T) {
			if source == "../outside" && symlink != nil {
				t.Skipf("could not create symlink: %v", symlink)
			}
			name := "child/.block"
			file := pack.File{Configs: []block.FileConfig{{Source: source, Target: "/etc/config"}}}
			if source == "./good.json" {
				name = ".block"
			}
			got, err := loadConfigs(filesystem(repo), name, file)
			if want == "" {
				if err != nil || string(got.Configs[0].Data) != "{}\n" {
					t.Fatalf("loading %s: %v", source, err)
				}
			} else if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("expected error containing %q, got %v", want, err)
			}
		})
	}
}

func TestResolveDoesNotSkipBlockWithMissingConfig(t *testing.T) {
	folder := t.TempDir()
	for name, content := range map[string]string{
		".stack": `{"version":1,"type":"gateway","image":{"name":"caddy","version":"2"}}`,
		".block": `{"version":1,"type":"component","image":{"name":"example"},"configs":[{"source":"./missing.json","target":"/etc/config"}]}`,
	} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Resolve(folder); err == nil || !strings.Contains(err.Error(), "missing.json") {
		t.Fatalf("expected missing config error, got %v", err)
	}
}
