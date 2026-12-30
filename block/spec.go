// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package block

type Template interface {
	Apply(Block) (Block, error)
}

type specs struct {
	Type      string            `json:"Type"`
	Name      string            `json:"Name"`
	Path      string            `json:"Path"`
	URL       string            `json:"Url"`
	Hash      string            `json:"Hash"`
	Network   string            `json:"Network"`
	Bridge    string            `json:"Bridge"`
	Addr      Addr              `json:"Addr"`
	Image     Image             `json:"Image"`
	Artifact  Artifact          `json:"-"`
	Prefix    string            `json:"-"`
	Mode      string            `json:"Mode,omitempty"`
	Command   []string          `json:"Command"`
	Args      []string          `json:"Args"`
	Endpoints []Endpoint        `json:"Endpoints"`
	Volumes   []Volume          `json:"Volumes"`
	Configs   []FileConfig      `json:"Configs,omitempty"`
	Envs      []Env             `json:"Envs"`
	Health    Health            `json:"Health,omitempty"`
	Labels    map[string]string `json:"Labels"`
	// ContainerLabels are runtime task/container labels. They are separate
	// from block/service labels so image metadata does not leak into providers
	// that watch container labels, such as stock Traefik's Docker provider.
	ContainerLabels map[string]string `json:"ContainerLabels,omitempty"`
	Replicas        uint64            `json:"Replicas"`
	Link            Block             `json:"Link"`
	Gateway         Block             `json:"-"`
	Root            Block             `json:"-"`
	Parent          Block             `json:"-"`
	Self            Block             `json:"-"`
	Rank            uint64            `json:"-"`
	Children        map[string]Block  `json:"-"`
}

type Addr struct {
	Address string `json:"address"`
	Subnet  uint8  `json:"subnet"`
}

func Spec(templates ...Template) Template {
	return Config{templates: templates}
}

type Config struct {
	templates []Template
}

func (config Config) Apply(b Block) (Block, error) {
	for _, template := range config.templates {
		var err error
		b, err = template.Apply(b)
		if err != nil {
			return nil, err
		}
	}

	return b, nil
}

func (b block) spec() *specs {
	return b.specs
}

// Apply leaves the target unchanged; concrete block types add their own templates.
func (b block) Apply(target Block) (Block, error) {
	return target, nil
}

// Reflect preserves the fully wrapped block for parent and self references.
type Reflect struct {
	Self Block
}

func (reflect Reflect) Apply(b Block) (Block, error) {
	b.spec().Self = reflect.Self
	return b, nil
}
