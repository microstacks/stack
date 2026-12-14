// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package hub

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/docker/docker/api/types/swarm"
	"github.com/microstacks/stack/block"
	"github.com/microstacks/stack/component"
	stackdocker "github.com/microstacks/stack/docker"
	links "github.com/microstacks/stack/link"
	"github.com/microstacks/stack/pack"
	"github.com/microstacks/stack/service"
	"github.com/microstacks/stack/source"
)

// Stack is a Block Stack prepared for vector deployment.
type Stack struct {
	Name     string
	Location string
	Blocks   []block.Block
	Services []swarm.Service
}

// Repository is a collection of Block Stacks stored by a Hub URL.
type Repository struct {
	Root   string
	Stacks map[string]Stack
}

// Gateway is the router and root boundary of a filesystem Block Stack.
type Gateway struct {
	block.Block
	repository *Repository
	name       string
}

func (current Gateway) Domain() string {
	return current.name
}

func (current Gateway) Root(children ...block.Block) (block.Block, error) {
	if len(children) > 1 {
		return nil, fmt.Errorf("root accepts at most one block")
	}
	if len(children) == 1 {
		return current.seed(children[0])
	}
	stack := current.repository.Stacks[current.name]
	for _, candidate := range stack.Blocks {
		if candidate.Inspect().Type != block.GATEWAY && candidate.Inspect().Path == block.ROOT {
			return candidate, nil
		}
	}
	return nil, fmt.Errorf("root block not found")
}

func (current Gateway) seed(child block.Block, templates ...block.Template) (block.Block, error) {
	if _, err := current.Root(); err == nil {
		return nil, fmt.Errorf("root block already exists at /")
	}
	child = block.Gateway(current)(child)
	child = block.Path(block.ROOT)(child)
	if child.Inspect().Hash == "" {
		child = block.Hash(block.MD5(block.ROOT + child.Inspect().Image.String()))(child)
	}
	created, err := block.Seed(child, templates...)
	if err != nil {
		return nil, err
	}
	created, _ = block.Reflect{Self: created}.Apply(created)
	stack := current.repository.Stacks[current.name]
	stack.Blocks = append(stack.Blocks, created)
	current.repository.Stacks[current.name] = stack
	return created, nil
}

func (current Gateway) Stack(child block.Block, templates ...block.Template) (block.Block, error) {
	return current.seed(child, templates...)
}

// Connect opens a Block Stack repository at a filesystem path or file URL.
// Use Resolve to read a Block Stack from a remote source.
func Connect(address string) (*Repository, error) {
	address = strings.TrimSpace(address)
	if address == "" {
		address = "."
	}
	if strings.HasPrefix(address, "https://") {
		return nil, fmt.Errorf("remote Hub transport is not available: %s", address)
	}
	if strings.HasPrefix(address, "file://") {
		parsed, err := url.Parse(address)
		if err != nil || parsed.Path == "" || parsed.RawQuery != "" || parsed.Fragment != "" {
			return nil, fmt.Errorf("invalid Hub URL %q", address)
		}
		if parsed.Host != "" && parsed.Host != "localhost" {
			return nil, fmt.Errorf("file Hub host must be local: %s", parsed.Host)
		}
		address, err = url.PathUnescape(parsed.Path)
		if err != nil {
			return nil, err
		}
	} else if strings.Contains(address, "://") {
		return nil, fmt.Errorf("unsupported Hub URL %q", address)
	}
	return open(address)
}

func open(directory string) (*Repository, error) {
	root, err := filepath.Abs(directory)
	if err != nil {
		return nil, err
	}
	repository := &Repository{Root: root, Stacks: map[string]Stack{}}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	files := map[string]map[string]pack.File{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		folder := filepath.Join(root, entry.Name())
		if _, err := os.Stat(filepath.Join(folder, pack.Stack)); err != nil {
			continue
		}
		current, manifests, err := build(folder, entry.Name())
		if err != nil {
			return nil, err
		}
		repository.Stacks[entry.Name()] = current
		files[entry.Name()] = manifests
	}
	if err := connect(repository.Stacks, files); err != nil {
		return nil, err
	}
	return repository, nil
}

// Init creates a filesystem Block Stack router.
func (repository *Repository) Init(name string, templates ...block.Template) (Gateway, error) {
	if _, found := repository.Stacks[name]; found {
		return Gateway{}, fmt.Errorf("block stack %s already exists", name)
	}
	hash := block.MD5(name)
	base := block.New(
		block.From("microstacks/router:latest"),
		block.Path(hash),
		block.Hash(hash),
		block.Kind(block.GATEWAY),
		block.Scale(0),
	)
	var err error
	base, err = block.Spec(templates...).Apply(base)
	if err != nil {
		return Gateway{}, err
	}
	base, err = block.Env{Key: "DOMAIN", Value: name}.Apply(base)
	if err != nil {
		return Gateway{}, err
	}
	current := Gateway{Block: base, repository: repository, name: name}
	current.Block = block.Gateway(current)(current.Block)
	current.Block, _ = block.Reflect{Self: current}.Apply(current.Block)
	repository.Stacks[name] = Stack{Name: name, Location: filepath.Join(repository.Root, name), Blocks: []block.Block{current}}
	return current, nil
}

// Expose creates a router linked to an existing filesystem block.
func (repository *Repository) Expose(name string, templates ...block.Template) (block.Block, error) {
	probe, err := block.Spec(templates...).Apply(block.New(block.From("microstacks/router:latest")))
	if err != nil {
		return nil, err
	}
	target := probe.Inspect().Link
	if target == nil {
		return nil, fmt.Errorf("source block is required")
	}
	file := pack.Encode(target)
	file.Type = block.GATEWAY
	file.Link = target.Domain()
	specs := file.Templates()
	if reference := probe.Inspect().Labels[source.Label]; reference != "" {
		specs = append(specs, block.Label{Key: source.Label, Value: reference})
	}
	current, err := repository.Init(name, specs...)
	if err != nil {
		return nil, err
	}
	current.Block, err = block.Reference{Block: target}.Apply(current.Block)
	if err != nil {
		return nil, err
	}
	stack := repository.Stacks[name]
	stack.Blocks[0] = current
	repository.Stacks[name] = stack
	return current, nil
}

// Gateway returns a filesystem Block Stack router.
func (repository *Repository) Gateway(name string) (Gateway, error) {
	stack, found := repository.Stacks[name]
	if !found || len(stack.Blocks) == 0 {
		return Gateway{}, fmt.Errorf("block stack %s not found", name)
	}
	return Gateway{Block: stack.Blocks[0], repository: repository, name: name}, nil
}

// Resolve finds a router or nested block by address.
func (repository *Repository) Resolve(address string) (block.Block, error) {
	name, path := block.Parse(address)
	gateway, err := repository.Gateway(name)
	if err != nil {
		return nil, err
	}
	if path == "" {
		return gateway, nil
	}
	root, err := gateway.Root()
	if err != nil {
		return nil, err
	}
	if path == block.ROOT {
		return root, nil
	}
	return root.Locate(path)
}

// Lookup resolves an internal block or filesystem Block Stack reference.
func (repository *Repository) Lookup(input source.Source, bases ...string) (block.Block, error) {
	switch input.Type {
	case source.Auto:
		return repository.Resolve(input.Value)
	case source.Remote:
		return nil, fmt.Errorf("remote Block Stack references require StackHub support: %s", input.Value)
	case source.Local:
		base := repository.Root
		if len(bases) > 0 && bases[0] != "" {
			base = bases[0]
		}
		location, err := input.Location(base)
		if err != nil {
			return nil, err
		}
		location, err = filepath.EvalSymlinks(location)
		if err != nil {
			return nil, fmt.Errorf("resolve Block Stack %s: %w", input.Value, err)
		}
		current, _, err := build(location, filepath.Base(location))
		if err != nil {
			return nil, fmt.Errorf("load Block Stack %s: %w", input.Value, err)
		}
		return domain{Block: current.Blocks[0], name: filepath.Base(location)}, nil
	default:
		return nil, fmt.Errorf("source %s is not a Block Stack", input.Value)
	}
}

// Domains lists filesystem Block Stacks.
func (repository *Repository) Domains() []string {
	var names []string
	for name := range repository.Stacks {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Commit persists a Block Stack to the connected repository.
func (repository *Repository) Commit(name string) error {
	stack, found := repository.Stacks[name]
	if !found || len(stack.Blocks) == 0 {
		return fmt.Errorf("block stack %s not found", name)
	}
	if err := os.MkdirAll(stack.Location, 0755); err != nil {
		return err
	}
	if err := write(filepath.Join(stack.Location, pack.Stack), encode(stack.Blocks[0])); err != nil {
		return err
	}
	root, err := (Gateway{Block: stack.Blocks[0], repository: repository, name: name}).Root()
	if err != nil {
		if strings.Contains(err.Error(), "root block not found") {
			return nil
		}
		return err
	}
	var blocks []block.Block
	if err := persist(stack.Location, root, &blocks); err != nil {
		return err
	}
	stack.Blocks = append([]block.Block{stack.Blocks[0]}, blocks...)
	repository.Stacks[name] = stack
	return nil
}

// Delete removes a Block Stack or block from the repository.
func (repository *Repository) Delete(current block.Block) error {
	name := current.Domain()
	stack, found := repository.Stacks[name]
	if !found {
		return fmt.Errorf("block stack %s not found", name)
	}
	path := current.Inspect().Path
	if current.Inspect().Type == block.GATEWAY {
		if err := os.RemoveAll(stack.Location); err != nil {
			return err
		}
		delete(repository.Stacks, name)
		return nil
	}
	if path == "" || path == block.ROOT {
		entries, err := os.ReadDir(stack.Location)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if entry.Name() == pack.Stack {
				continue
			}
			if err := os.RemoveAll(filepath.Join(stack.Location, entry.Name())); err != nil {
				return err
			}
		}
	} else if err := os.RemoveAll(filepath.Join(stack.Location, strings.TrimPrefix(path, "/"))); err != nil {
		return err
	}
	return nil
}

func persist(root string, current block.Block, blocks *[]block.Block) error {
	*blocks = append(*blocks, current)
	location := strings.Trim(current.Inspect().Path, "/")
	folder := root
	if location != "" {
		folder = filepath.Join(root, filepath.FromSlash(location))
	}
	if err := os.MkdirAll(folder, 0755); err != nil {
		return err
	}
	file := encode(current)
	if err := write(filepath.Join(folder, pack.Block), file); err != nil {
		return err
	}
	children, err := current.Children()
	if err != nil {
		return err
	}
	sort.Slice(children, func(left int, right int) bool { return children[left].Inspect().Path < children[right].Inspect().Path })
	for _, child := range children {
		if err := persist(root, child, blocks); err != nil {
			return err
		}
	}
	return nil
}

func encode(current block.Block) pack.File {
	file := pack.Encode(current)
	if current.Inspect().Link == nil {
		return file
	}
	target := current.Inspect().Link
	file.Link = target.Domain()
	if target.Inspect().Type != block.GATEWAY && target.Inspect().Path != block.ROOT {
		file.Link += target.Inspect().Path
	}
	return file
}

func write(name string, file pack.File) error {
	payload, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(name, append(payload, '\n'), 0644)
}

type domain struct {
	block.Block
	name string
}

func (current domain) Domain() string {
	return current.name
}

// Read prepares blocks from a filesystem or GitHub source. External
// dependencies remain declarations until their Vector Maps are bound.
func Read(directory string, name string) (map[string]Stack, error) {
	current, err := Resolve(directory, name)
	if err != nil {
		return nil, err
	}
	return map[string]Stack{current.Name: current}, nil
}

// Resolve reads one Block Stack from a local directory, public GitHub repository,
// or public StackHub listing. The directory or repository name is used unless overridden.
func Resolve(address string, names ...string) (Stack, error) {
	return definition(githubAPI, stackHubAPI, address, names...)
}

// ResolveForDeploy marks the existing StackHub lookup as a deploy request.
// Local and GitHub sources resolve exactly as they do with Resolve.
func ResolveForDeploy(address string, names ...string) (Stack, error) {
	catalog := stackHubAPI
	catalog.deploy = true
	return definition(githubAPI, catalog, address, names...)
}

func definition(api github, catalog stackHub, address string, names ...string) (Stack, error) {
	if len(names) > 1 {
		return Stack{}, fmt.Errorf("expected at most one Block Stack name")
	}
	repository, found, err := catalog.resolve(address)
	if !found && err == nil {
		repository, found, err = remote(address)
	}
	if err != nil {
		return Stack{}, err
	}
	if found {
		name := repository.name
		if len(names) == 1 && names[0] != "" {
			name = names[0]
		}
		return api.read(repository, name)
	}
	location, err := filepath.Abs(address)
	if err != nil {
		return Stack{}, err
	}
	name := filepath.Base(location)
	if len(names) == 1 && names[0] != "" {
		name = names[0]
	}
	return prepare(filesystem(location), location, name)
}

func prepare(files contents, location, name string) (Stack, error) {
	current, manifests, err := compose(files, location, name)
	if err != nil {
		return Stack{}, err
	}
	stacks := map[string]Stack{name: current}
	if err := compile(stacks, name, manifests); err != nil {
		return Stack{}, err
	}
	return current, nil
}

// Load projects Block Stack blocks into Docker service templates.
func Load(directory string, name string, host string) (map[string]Stack, error) {
	current, err := Resolve(directory, name)
	if err != nil {
		return nil, err
	}
	runtime, err := stackdocker.Connect(host)
	if err != nil {
		return nil, err
	}
	for _, instance := range current.Blocks {
		spec, err := runtime.Spec(instance)
		if err != nil {
			return nil, err
		}
		current.Services = append(current.Services, swarm.Service{ID: instance.Inspect().Hash, Spec: spec})
	}
	return map[string]Stack{current.Name: current}, nil
}

func compile(stacks map[string]Stack, name string, manifests map[string]pack.File) error {
	current := stacks[name]
	for _, instance := range current.Blocks {
		path := instance.Inspect().Path
		if instance.Inspect().Type == block.GATEWAY {
			path = ""
		}
		file := manifests[path]
		if file.Link == "" {
			continue
		}
		target, err := resolve(stacks, file.Link)
		if err != nil {
			target = external(file.Link)
		}
		if _, err := links.Block(instance, target).Apply(instance); err != nil {
			return err
		}
	}
	return nil
}

func external(address string) block.Block {
	name, _ := block.Parse(address)
	hash := block.MD5(name)
	target := block.New(
		block.From("scratch"),
		block.Path(hash),
		block.Hash(hash),
		block.Kind(block.GATEWAY),
	)
	return domain{Block: target, name: name}
}

func scan(location string, name string) (map[string]string, error) {
	folders := map[string]string{name: location}
	pending := []string{name}
	for len(pending) > 0 {
		current := pending[0]
		pending = pending[1:]
		folder := folders[current]
		references, err := references(folder)
		if err != nil {
			return nil, err
		}
		for _, reference := range references {
			input, err := source.Parse(reference)
			if err != nil {
				return nil, fmt.Errorf("invalid dependency reference %s: %w", reference, err)
			}
			dependency := ""
			candidate := ""
			switch input.Type {
			case source.Auto:
				dependency, _ = block.Parse(input.Value)
				if dependency == current {
					continue
				}
				candidate = filepath.Join(filepath.Dir(folder), dependency)
			case source.Local:
				candidate, err = input.Location(folder)
				if err != nil {
					return nil, err
				}
				candidate, err = filepath.EvalSymlinks(candidate)
				if err != nil {
					return nil, fmt.Errorf("resolve dependency %s: %w", reference, err)
				}
				dependency = filepath.Base(candidate)
			case source.Remote:
				return nil, fmt.Errorf("remote Block Stack references require StackHub support: %s", reference)
			default:
				return nil, fmt.Errorf("dependency %s is not a Block Stack", reference)
			}
			if existing, found := folders[dependency]; found {
				if filepath.Clean(existing) != filepath.Clean(candidate) {
					return nil, fmt.Errorf("dependency name %s refers to both %s and %s", dependency, existing, candidate)
				}
				continue
			}
			if _, err := os.Stat(filepath.Join(candidate, pack.Stack)); err != nil {
				return nil, fmt.Errorf("dependency %s is unavailable at %s", dependency, candidate)
			}
			folders[dependency] = candidate
			pending = append(pending, dependency)
		}
	}
	return folders, nil
}

func references(folder string) ([]string, error) {
	found := map[string]bool{}
	err := filepath.WalkDir(folder, func(name string, entry os.DirEntry, failure error) error {
		if failure != nil {
			return failure
		}
		if entry.IsDir() || entry.Name() != pack.Block && entry.Name() != pack.Stack {
			return nil
		}
		file, err := pack.Read(name)
		if err != nil {
			return err
		}
		if file.Link == "" {
			return nil
		}
		reference := file.Link
		if file.Labels[source.Label] != "" {
			reference = file.Labels[source.Label]
		}
		if reference != "" {
			found[reference] = true
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	var result []string
	for name := range found {
		result = append(result, name)
	}
	sort.Strings(result)
	return result, nil
}

type contents interface {
	Read(name string) (pack.File, error)
	Directories(name string) ([]string, error)
}

type filesystem string

func (folder filesystem) Read(name string) (pack.File, error) {
	return pack.Read(filepath.Join(string(folder), filepath.FromSlash(name)))
}

func (folder filesystem) Directories(name string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(string(folder), filepath.FromSlash(name)))
	if err != nil {
		return nil, err
	}
	var directories []string
	for _, entry := range entries {
		if entry.IsDir() {
			directories = append(directories, entry.Name())
		}
	}
	return directories, nil
}

func build(folder string, name string) (Stack, map[string]pack.File, error) {
	return compose(filesystem(folder), folder, name)
}

func compose(files contents, location, name string) (Stack, map[string]pack.File, error) {
	router, err := files.Read(pack.Stack)
	if err != nil {
		return Stack{}, nil, fmt.Errorf("read router: %w", err)
	}
	hash := block.MD5(name)
	base := block.New(
		block.From(router.Image.String()),
		block.Path(hash),
		block.Hash(hash),
		block.Kind(block.GATEWAY),
		block.Scale(0),
	)
	base, err = block.Spec(router.Templates()...).Apply(base)
	if err != nil {
		return Stack{}, nil, err
	}
	base, err = block.Env{Key: "DOMAIN", Value: name}.Apply(base)
	if err != nil {
		return Stack{}, nil, err
	}
	routerBlock := domain{Block: base, name: name}
	routerBlock.Block = block.Gateway(routerBlock)(routerBlock.Block)
	routerBlock.Block, _ = block.Reflect{Self: routerBlock}.Apply(routerBlock.Block)
	current := Stack{Name: name, Location: location, Blocks: []block.Block{routerBlock}}
	manifests := map[string]pack.File{"": router}
	if err := seed(files, routerBlock, ".", manifests, &current.Blocks); err != nil {
		return Stack{}, nil, err
	}
	for _, instance := range current.Blocks {
		if _, err := (block.Label{Key: block.STACK, Value: hash}).Apply(instance); err != nil {
			return Stack{}, nil, err
		}
	}
	return current, manifests, nil
}

func seed(files contents, parent block.Block, folder string, manifests map[string]pack.File, blocks *[]block.Block) error {
	file, err := files.Read(path.Join(folder, pack.Block))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	base := cast(block.New(
		block.From(file.Image.String()),
		block.Tag(file.Name),
		block.Kind(file.Type),
		block.Rank(file.Rank),
		block.Mode(file.Mode),
		block.Scale(0),
	))
	var current block.Block
	if parent.Inspect().Type == block.GATEWAY {
		base = block.Gateway(parent)(base)
		base = block.Path(block.ROOT)(base)
		base = block.Hash(file.Hash)(base)
		current, err = block.Seed(base, file.Templates()...)
	} else {
		current, err = parent.Stack(base, file.Templates()...)
	}
	if err != nil {
		return err
	}
	current, _ = block.Reflect{Self: current}.Apply(current)
	manifests[current.Inspect().Path] = file
	*blocks = append(*blocks, current)
	directories, err := files.Directories(folder)
	if err != nil {
		return err
	}
	sort.Strings(directories)
	for _, child := range directories {
		if err := seed(files, current, path.Join(folder, child), manifests, blocks); err != nil {
			return err
		}
	}
	return nil
}

func connect(stacks map[string]Stack, files map[string]map[string]pack.File) error {
	repository := &Repository{Stacks: stacks}
	for name, current := range stacks {
		for _, instance := range current.Blocks {
			path := instance.Inspect().Path
			if instance.Inspect().Type == block.GATEWAY {
				path = ""
			}
			file := files[name][path]
			if file.Link == "" {
				continue
			}
			reference := file.Link
			if file.Labels[source.Label] != "" {
				reference = file.Labels[source.Label]
			}
			input, err := source.Parse(reference)
			if err != nil {
				return fmt.Errorf("invalid Block Stack reference %s: %w", reference, err)
			}
			var target block.Block
			if input.Type == source.Auto {
				target, err = resolve(stacks, file.Link)
			} else {
				target, err = repository.Lookup(input, current.Location)
			}
			if err != nil {
				return err
			}
			if _, err := links.Block(instance, target).Apply(instance); err != nil {
				return err
			}
		}
	}
	return nil
}

func cast(base block.Block) block.Block {
	switch base.Inspect().Type {
	case block.COMPONENT:
		return component.Component{Block: base}
	case block.SERVICE:
		return service.Service{Block: base}
	default:
		return base
	}
}

func resolve(stacks map[string]Stack, address string) (block.Block, error) {
	domain, path := block.Parse(address)
	current, found := stacks[domain]
	if !found {
		return nil, fmt.Errorf("dependency %s is unavailable", domain)
	}
	if path == "" {
		return current.Blocks[0], nil
	}
	for _, candidate := range current.Blocks {
		if candidate.Inspect().Path == path {
			return candidate, nil
		}
	}
	return nil, fmt.Errorf("dependency %s is unavailable", address)
}
