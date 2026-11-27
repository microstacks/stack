// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package block

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"path"
	"strings"
)

const (
	ROOT     = "/"
	BLOCK    = "com.microstacks.block"
	MODE     = "com.microstacks.routing.mode"
	DEFAULT  = "block"
	absolute = "absolute"
	relative = "relative"
)

// Modify applies a runtime mutation to a block.
type Modify func(Block) (Block, error)

// Block is a control-plane specification.
type Block interface {
	Template

	Locate(address string) (Block, error)
	Address() (string, error)
	Domain() string

	Stack(Block, ...Template) (Block, error)
	Update(...Modify) (Block, error)
	Remove() (Block, error)
	Children() ([]Block, error)
	Links() ([]Block, error)
	Inspect() specs

	fits(Block) bool
	spec() *specs
	Templates() ([]Template, error)
}

type block struct {
	*specs
}

type Option func(Block) Block

// Apply allows construction options to be persisted and replayed as templates.
func (option Option) Apply(target Block) (Block, error) {
	if option == nil {
		return nil, fmt.Errorf("nil option")
	}
	return option(target), nil
}

func Tag(name string) Option {
	return func(target Block) Block {
		target.spec().Name = name
		return target
	}
}

func Rank(rank uint64) Option {
	return func(target Block) Block {
		target.spec().Rank = rank
		return target
	}
}

func Scale(replicas uint64) Option {
	return func(target Block) Block {
		target.spec().Replicas = replicas
		return target
	}
}

func Network(network string) Option {
	return func(target Block) Block {
		target.spec().Network = network
		return target
	}
}

func Bridge(network string) Option {
	return func(target Block) Block {
		target.spec().Bridge = network
		return target
	}
}

func Address(address string, subnet uint8) Option {
	return func(target Block) Block {
		target.spec().Addr = Addr{
			Address: address,
			Subnet:  subnet,
		}
		return target
	}
}

func Path(path string) Option {
	return func(target Block) Block {
		target.spec().Path = path
		return target
	}
}

func Hash(hash string) Option {
	return func(target Block) Block {
		target.spec().Hash = hash
		return target
	}
}

func Mode(mode string) Option {
	return func(target Block) Block {
		target.spec().Mode = Normalize(mode)
		return target
	}
}

func Normalize(mode string) string {
	mode = strings.TrimSpace(mode)
	if strings.EqualFold(mode, absolute) {
		return absolute
	}
	if strings.EqualFold(mode, relative) {
		return relative
	}
	return relative
}

func Gateway(gateway Block) Option {
	return func(target Block) Block {
		target.spec().Gateway = gateway
		return target
	}
}

// Root sets the root block reference
func Root(root Block) Option {
	return func(target Block) Block {
		target.spec().Root = root
		return target
	}
}

func New(artifact Artifact, opts ...Option) Block {
	labels := map[string]string{}

	image := artifact.artifact()

	b := block{
		specs: &specs{
			Type:            DEFAULT,
			Name:            path.Base(image.Name),
			Image:           image,
			Artifact:        artifact,
			Endpoints:       []Endpoint{},
			Labels:          labels,
			ContainerLabels: map[string]string{},
			Volumes:         []Volume{},
			Envs:            []Env{},
			Children:        map[string]Block{},
			Replicas:        0,
			Rank:            0,
		},
	}

	var target Block = b

	for _, option := range opts {
		target = option(target)
	}

	return target
}

func MD5(path string) string {
	hash := md5.Sum([]byte(path))      // Compute MD5 hash
	return hex.EncodeToString(hash[:]) // Convert to hex string
}

func (instance block) Update(updates ...Modify) (Block, error) {
	var current Block
	var err error

	current = instance
	for _, update := range updates {
		if current, err = update(current); err != nil {
			return nil, fmt.Errorf("failed to update block: %w", err)
		}
	}

	return current, nil
}

func (instance block) Remove() (Block, error) {
	labels := instance.specs.Labels
	parent := instance.specs.Parent
	if parent != nil && labels[PATH] != ROOT {
		delete(instance.specs.Parent.spec().Children, instance.specs.Hash)
	}
	return instance, nil
}

// Domain returns the domain owned by the block's router.
func (instance block) Domain() string {
	return instance.spec().Gateway.Domain()
}

func (parent block) fits(child Block) bool {
	switch parent.specs.Type {
	case GATEWAY:
		return child.spec().Type == COMPONENT || child.spec().Type == SERVICE
	case COMPONENT:
		return child.spec().Type == COMPONENT || child.spec().Type == SERVICE
	case SERVICE:
		return child.spec().Type == SERVICE
	default:
		return child.spec().Rank > parent.specs.Rank
	}
}

// apply keeps artifact and type-template ordering identical for roots and children.
func apply(target Block, spec []Template) (Block, error) {
	if target.spec().Artifact != nil {
		spec = append(spec, target.spec().Artifact)
	}
	spec = append(spec, target)
	Dump(spec)
	return Spec(spec...).Apply(target)
}

// Seed applies templates to a root whose identity has already been assigned.
func Seed(root Block, spec ...Template) (Block, error) {
	root, err := apply(root, spec)
	if err != nil {
		return nil, err
	}

	target := root.spec()
	if target.Gateway != nil {
		for _, endpoint := range target.Endpoints {
			root, err = endpoint.Add(target.Gateway)(root)
			if err != nil {
				return nil, err
			}
		}
	}

	return root, nil
}

// Stack derives a child's identity, validates its topology, and attaches it.
func (parent block) Stack(child Block, spec ...Template) (Block, error) {
	if child == nil {
		return nil, fmt.Errorf("child block is nil")
	}

	owner := parent.spec()
	target := child.spec()

	location := path.Join(owner.Path, target.Name)

	for _, sibling := range owner.Children {
		if sibling.spec().Path == location {
			return nil, fmt.Errorf("block sibling with path '%s' already exists", location)
		}
	}

	target.Path = location

	if owner.Gateway != nil {
		target.Network = owner.Gateway.spec().Network
		if target.Bridge == "" {
			target.Bridge = owner.Gateway.spec().Bridge
		}
	}

	target.Gateway = owner.Gateway

	// Identity is stable for a block's structural path and image.
	if target.Hash == "" {
		target.Hash = MD5(location + target.Image.String())
	}

	// Keep Parent unset until templates and topology validation succeed.
	var err error
	child, err = apply(child, spec)
	if err != nil {
		return nil, err
	}

	if err := link(owner, target); err != nil {
		return nil, err
	}

	if err := clash(owner, target); err != nil {
		return nil, err
	}

	if !parent.fits(child) {
		return nil, fmt.Errorf("%s(%d) block cannot fit on %s(%d) block",
			child.Inspect().Type,
			child.Inspect().Rank,
			parent.Type,
			parent.Rank,
		)
	}

	if owner.Self != nil {
		target.Parent = owner.Self
	} else {
		target.Parent = parent
	}

	// Templates define endpoints before attachment; record the parent export now.
	if target.Parent != nil {
		for _, endpoint := range target.Endpoints {
			child, err = endpoint.Add(target.Parent)(child)
			if err != nil {
				return nil, err
			}
		}
	}

	owner.Children[target.Hash] = child

	return child, nil
}

func link(parent *specs, child *specs) error {
	if child.Link == nil {
		return nil
	}
	return nil
}

func clash(parent *specs, child *specs) error {
	for _, endpoint := range endpoints(child) {
		for _, sibling := range parent.Children {
			spec := sibling.spec()
			for _, candidate := range endpoints(spec) {
				if port(endpoint) != port(candidate) || endpoint.Protocol != candidate.Protocol {
					continue
				}
				if routed(child.Type) && routed(spec.Type) {
					continue
				}
				return fmt.Errorf("endpoint %s/%d already used by %s", endpoint.Protocol, port(endpoint), spec.Path)
			}
		}
	}
	return nil
}

func port(endpoint Endpoint) uint16 {
	if endpoint.Virtual != 0 {
		return endpoint.Virtual
	}
	return endpoint.Port
}

func endpoints(spec *specs) []Endpoint {
	if len(spec.Endpoints) > 0 {
		return spec.Endpoints
	}
	if spec.Link == nil {
		return nil
	}
	return spec.Link.Inspect().Endpoints
}

func routed(kind string) bool {
	return kind == COMPONENT || kind == ROUTER || kind == GATEWAY
}

// Endpoints query function to retrieve all endpoints and pass them to a callback
func (parent block) Children() ([]Block, error) {
	var blocks []Block
	for _, child := range parent.spec().Children {
		blocks = append(blocks, child)
	}
	return blocks, nil
}

// Links returns all blocks in the same domain whose LINK label points to this
// block's hash.  The Docker implementation overrides this to scan all domains.
func (target block) Links() ([]Block, error) {
	if target.specs.Gateway == nil {
		return nil, nil
	}
	var result []Block
	scan(target.specs.Gateway, target.specs.Hash, target.specs.Network, &result)
	return result, nil
}

func scan(current Block, reference string, network string, result *[]Block) {
	spec := current.spec()
	target := Target(spec.Labels)
	if target == reference && (spec.Bridge == network || (spec.Bridge == "" && spec.Network == network)) {
		*result = append(*result, current)
	}
	children, _ := current.Children()
	for _, child := range children {
		scan(child, reference, network, result)
	}
}

// Query implements Block
func (instance block) Spec() specs {
	return *instance.spec()
}

func (instance block) Inspect() specs {
	spec := instance.spec()
	// Populate URL field with user-friendly address
	if url, err := instance.Address(); err == nil {
		spec.URL = url
	}
	return *spec
}

// Vector interface methods are available through embedded *Instance in specs
// No delegation needed - transitive embedding works!

// Locate performs relative search from current block
// Supports nested paths: "mysql" or "wordpress/mysql"
// Strips leading "/" if present for convenience
func (instance block) Locate(address string) (Block, error) {
	address = strings.TrimSpace(address)

	// Strip leading "/" if present (for convenience)
	address = strings.TrimPrefix(address, "/")

	// Empty address returns self
	if address == "" {
		return instance.spec().Self, nil
	}

	// Split path into segments
	parts := strings.Split(address, "/")
	var current Block = instance

	// Navigate through each segment
	for _, part := range parts {
		if part == "" {
			continue
		}

		// Search in current block's direct children
		children, err := current.Children()
		if err != nil {
			return nil, err
		}

		found := false
		for _, child := range children {
			if child.Inspect().Name == part {
				current = child
				found = true
				break
			}
		}

		if !found {
			return nil, fmt.Errorf("block %s not found", part)
		}
	}

	return current, nil
}

func (instance block) Address() (string, error) {
	spec := instance.spec()

	// Gateway may not be set yet during initialization
	if spec.Gateway == nil {
		return spec.Path, nil
	}

	// Get domain from gateway
	domain := spec.Gateway.Domain()

	switch spec.Type {
	case GATEWAY:
		// Gateway: return domain only
		return domain, nil

	case COMPONENT:
		// Component: parent domain + route
		// /na/api -> "na.localhost/api"
		if spec.Parent != nil {
			parentAddr, err := spec.Parent.Address()
			if err != nil {
				return "", err
			}
			return join(parentAddr, spec.Name), nil
		}
		return spec.Name, nil

	case SERVICE:
		// Service: return parent domain + service name
		// Same pattern as components: domain/path
		// /na/mysql -> "na.localhost/mysql"
		if spec.Parent != nil {
			parentAddr, err := spec.Parent.Address()
			if err != nil {
				return "", err
			}
			return join(parentAddr, spec.Name), nil
		}
		return spec.Name, nil

	default:
		return spec.Path, nil
	}
}

func join(parent string, name string) string {
	if strings.HasSuffix(parent, "/") {
		return parent + name
	}
	return parent + "/" + name
}

func (instance block) Templates() ([]Template, error) {
	return nil, nil
}

// Parse extracts domain and address from a notation string.
// The domain is everything before the first "/", the address is everything after.
//
// Examples:
//   - Parse("localhost")          -> ("localhost", "")
//   - Parse("localhost/")         -> ("localhost", "/")
//   - Parse("localhost/api")      -> ("localhost", "/api")
//   - Parse("example.com")        -> ("example.com", "")
//   - Parse("example.com/api")    -> ("example.com", "/api")
//   - Parse("test.example.com")   -> ("test.example.com", "")
//   - Parse("/api/users")         -> ("", "/api/users")  // no domain — caller must reject
func Parse(notation string) (domain string, address string) {
	notation = strings.TrimSpace(notation)
	if strings.HasPrefix(notation, "/") {
		return "", notation
	}

	parts := strings.SplitN(notation, "/", 2)
	if len(parts) == 1 {
		return parts[0], ""
	}
	return parts[0], "/" + parts[1]
}
