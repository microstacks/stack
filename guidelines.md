<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see LICENSE). -->

# Microstacks Coding Guidelines

## Core Design Principle: Single-Word Meaningful Names

**Always use single-word, meaningful names for functions, variables, types, and methods.** If a good single-word name doesn't exist, the code needs refactoring. Break down complex logic into smaller parts until each piece has a clear, single-word name that makes sense.

This principle serves dual purposes:
1. **Naming Convention** - Creates clear, readable code with intuitive names
2. **Design Guide** - Forces breaking down complex logic into focused, single-purpose pieces

---

## 1. Variable Names

### ✅ GOOD: Full Single-Word Names
```go
// From docker/docker.go
func (client Docker) Root(spec ...block.Template) (block.Block, error) {
    var image string
    var templates []block.Template
    var options []block.Option
    var service service
    var docker Docker
    var child block.Block
}

// From docker/service.go
func (s service) Templates() ([]block.Template, error) {
    var templates []block.Template

    for key, value := range s.swarm.Spec.Labels {
        templates = append(templates, block.Label{
            Key:   key,
            Value: value,
        })
    }
}
```

### ❌ BAD: Abbreviations and Short Names
```go
// Don't do this:
var img string        // Use: image
var opts []Option     // Use: options
var temps []Template  // Use: templates
var svc service       // Use: service
var env []Env         // Use: envs or environment
var cfg Config        // Use: config
var ctx context       // Use: context (ctx is acceptable for context package)
```

---

## 2. Function and Method Names

### ✅ GOOD: Single-Word Verbs or Nouns
```go
// From block/block.go - Clear single-word verbs
func (instance block) Stack(child Block, spec ...Template) (Block, error)
func (instance block) Update(updates ...Modify) (Block, error)
func (instance block) Remove() (Block, error)
func (instance block) Inspect() specs
func (instance block) Find(path string) (Block, error)
func (instance block) Links() ([]Block, error)

// From docker/docker.go - Single-word that describes action
func Connect(url string) (Docker, error)

// From docker/service.go - Clear single-word methods
func (instance service) Templates() ([]block.Template, error)
func (instance service) Options() ([]block.Option, error)
func (instance service) Image() block.Manifest
func (instance service) Path() string
func (instance service) Parent() string
func (instance service) Link() string
```

### 🔄 REFACTOR: Multi-Word Names Indicate Need for Simplification
```go
// If you find yourself writing:
func buildTreeRecursive()
func processAndValidateInput()
func getAndTransformData()

// These suggest the function is doing too much. Break it down:
func tree()      // Just builds tree recursively
func validate()  // Just validates
func transform() // Just transforms
```

### 📐 API DESIGN: Parameter Structure

**Each API should take 0 or 1 mandatory parameter, with all other parameters as variadic arguments.**

This pattern provides:
1. **Flexibility** - Easy to extend APIs without breaking changes
2. **Consistency** - Uniform API patterns across the codebase
3. **Clarity** - Required vs. optional parameters are explicit
4. **Extensibility** - New options can be added without changing signatures

#### ✅ GOOD: 0 or 1 Mandatory + Variadic Pattern

```go
// From block/block.go - 1 mandatory (child) + variadic (spec)
func (parent block) Stack(child Block, spec ...Template) (Block, error)

// From block/block.go - 0 mandatory + variadic (updates)
func (instance block) Update(updates ...Modify) (Block, error)

// From docker/docker.go - 1 mandatory (domain) + variadic (spec)
func (client Docker) Init(domain string, spec ...Template) (block.Block, error)

// From docker/docker.go - 1 mandatory (domain) + variadic (spec)
func (client Docker) Root(domain string, spec ...Template) (block.Block, error)

// From gateway/gateway.go - 1 mandatory (domain) + variadic (spec)
func (g Gateway) Init(domain string, spec ...Template) (block.Block, error)

// From block/spec.go - No parameters at all
func (instance block) Remove() (Block, error)
func (instance block) Children() ([]Block, error)
```

#### ❌ BAD: Multiple Mandatory Parameters

```go
// Don't do this - too many mandatory parameters:
func Init(domain string, manifest block.Manifest, network string, replicas int) error

// Refactor using variadic pattern:
func Init(domain string, spec ...Template) error {
    // Extract manifest, network, replicas from spec
    // Provide sensible defaults if not in spec
}

// Don't do this - multiple required parameters:
func Stack(parent Block, child Block, path string, network string) error

// Refactor to make only the essential parameter mandatory:
func (parent Block) Stack(child Block, spec ...Template) error {
    // Extract path, network from spec
    // Use defaults if not provided
}
```

#### 💡 Pattern Benefits

1. **Easy Extension**: Add new parameters without breaking existing calls
   ```go
   // Original API
   client.Init("localhost")

   // Extended with new options - no breaking change
   client.Init("localhost",
       block.Manifest{Name: "custom-gateway"},
       block.Replicas(3))
   ```

2. **Default Behavior**: Functions work with minimal input
   ```go
   // Sensible defaults applied when no spec provided
   client.Init("localhost")  // Uses default gateway image
   ```

3. **Type Safety**: Use typed Templates instead of maps or configs
   ```go
   // Type-safe and self-documenting
   client.Init("localhost",
       block.Manifest{Name: "traefik", Version: "latest"},
       block.Env{Key: "LOG_LEVEL", Value: "debug"},
       block.Port{Number: 443, Protocol: "tcp"})
   ```


---

## 3. Type Names

### ✅ GOOD: Single-Word Type Names
```go
// From block/spec.go
type Addr struct {
    Address string
    Subnet  uint8
}

type Template interface {
    Apply(Block) (Block, error)
}

type Config struct {
    templates []Template
}

// From block/block.go
type Block interface { ... }
type Option func(Block) Block
type Modify func(Block) (Block, error)

// From docker/docker.go
type Docker struct {
    block.Block
    backend         *backend.Client
}

// From docker/service.go
type service struct {
    swarm swarm.Service
}
```

### ❌ BAD: Multi-Word or Verbose Type Names
```go
// Don't do this:
type BlockTemplate struct { ... }      // Use: Template
type ServiceConfiguration struct { ... } // Use: Config
type EndpointManager struct { ... }    // Break into smaller pieces
type TemplateApplier struct { ... }    // Use: Template (with Apply method)
```

---

## 4. Receiver Names

Receivers should reflect their **role** in the method, not just be abbreviated type names.

### ✅ GOOD: Role-Based Receiver Names
```go
// From block/block.go - 'parent' when stacking children
func (parent block) Stack(child Block, spec ...Template) (Block, error)

// From docker/docker.go - 'client' when using CLI/backend
func (client Docker) Init(gateway block.Manifest, spec ...block.Template) (block.Block, error)
func (client Docker) Templates() ([]block.Template, error)
func (client Docker) Remove() (block.Block, error)

// From docker/docker.go - 'current' when traversing/iterating
func (current Docker) links() (Docker, error)

// From docker/swarm.go - 'cluster' when managing swarm cluster
func (cluster swarm) Init() error
func (cluster swarm) Create(spec swarmtypes.ServiceSpec) error
func (cluster swarm) Update(name string, spec swarmtypes.ServiceSpec) error
func (cluster swarm) Remove(name string) error
func (cluster swarm) List() ([]swarmtypes.Service, error)
func (cluster swarm) Exists(name string) (bool, error)
func (cluster swarm) Active() (bool, error)
func (cluster swarm) Spec(instance block.Block) (swarmtypes.ServiceSpec, error)

// From router/router.go - type name when implementing interface
func (router Router) Apply(B block.Block) (block.Block, error)

// From component/component.go - type name when implementing interface
func (component Component) Apply(B block.Block) (block.Block, error)

// From service/service.go - full word receiver for simple accessor
func (instance service) Path() string
func (instance service) Parent() string
func (instance service) Image() block.Manifest
```

### ❌ BAD: Abbreviated or Generic Receiver Names
```go
// Don't do this:
func (d Docker) Method()       // Use: client, current, or docker based on role
func (b Block) Method()        // Use: parent, child, instance, target based on role
func (t Template) Method()     // Use: template (full word) or role-based name
func (c Config) Method()       // Use: config (full word)
func (s Service) Method()      // Use: instance or role-based name
```

### Real Examples from block/block.go
```go
// Context-specific receivers based on method's role:
func (instance block) Update(updates ...Modify) (Block, error)  // Transforming this instance
func (instance block) Remove() (Block, error)                   // Removing this instance
func (instance block) Root(spec ...Template) (Block, error)     // Getting root of instance
func (instance block) Find(path string) (Block, error)          // Searching from instance
func (target block) Links() ([]Block, error)                    // Finding who links to target
func (instance block) Inspect() specs                           // Inspecting this instance
func (parent block) Stack(child Block, ...) (Block, error)      // Parent stacking child
func (parent block) Children() ([]Block, error)                 // Parent listing children
func (parent block) fits(child Block) bool                      // Parent checking fit
```

---

## 5. Loop Variable Names

### ✅ GOOD: Descriptive Single-Word Names
```go
// From docker/docker.go
for _, current := range services {
    if current.Parent() == parent.Inspect().Path {
        options, err := current.Options()
        image := current.Image()
    }
}

// From block/endpoint.go
for _, candidate := range instance.spec().Endpoints {
    if candidate.Port == endpoint.Port {
        // ...
    }
}

// From component/component.go
for key, value := range instance.swarm.Spec.Labels {
    templates = append(templates, block.Label{
        Key:   key,
        Value: value,
    })
}

// From docker/swarm.go
for index, value := range strings {
    if index > 0 {
        result += separator
    }
    result += value
}
```

### ❌ BAD: Single-Letter or Abbreviated Loop Variables
```go
// Don't do this (unless trivial iteration):
for i, e := range endpoints { ... }    // Use: index, endpoint
for k, v := range labels { ... }       // Use: key, value
for _, svc := range services { ... }   // Use: service or current
for _, ep := range endpoints { ... }   // Use: endpoint or current
```

---

## 6. Import Aliases

Use semantic aliases that describe the **purpose** or **role** of the imported package.

### ✅ GOOD: Semantic Import Aliases
```go
// From docker/docker.go
import (
    manifest "github.com/docker/docker/api/types/image"
    backend "github.com/docker/docker/client"
)

// Usage is clear:
metadata, _, err := client.cli.ImageInspectWithRaw(ctx, image)
reader, err := client.cli.ImagePull(ctx, image, manifest.PullOptions{})
docker.cli, err = backend.NewClientWithOpts(backend.FromEnv)
```

### ❌ BAD: Technical or Abbreviated Aliases
```go
// Don't do this:
import (
    imagepkg "github.com/docker/docker/api/types/image"  // Use: manifest
    dockerclient "github.com/docker/docker/client"       // Use: backend
    blockpkg "github.com/microstacks/stack/block"        // Don't alias
)
```

---

## 7. Parameter Names

### ✅ GOOD: Full Single-Word Parameters
```go
// From block/block.go
func Tag(name string) Option
func Rank(rank uint64) Option
func Scale(replicas uint64) Option
func Network(network string) Option
func Address(address string, subnet uint8) Option
func Path(path string) Option

// From block/endpoint.go
func (endpoint Endpoint) Add(parent Block) Modify
func (endpoint Endpoint) Remove(parent Block) Modify

// From docker/docker.go
func Connect(url string) (Docker, error)
```

### ❌ BAD: Abbreviated Parameters
```go
// Don't do this:
func Tag(n string) Option              // Use: name
func Network(netID string) Option      // Use: network (or id if network struct is in scope)
func Address(addr string, sub uint8)   // Use: address, subnet
func Connect(u string)                 // Use: url
```

---

## 8. Package-Level Constants

### ✅ GOOD: Clear, Full-Word Constants
```go
// From block/block.go
const (
    ROOT    = "/"
    BLOCK   = "com.microstacks.block"
    DEFAULT = "block"
)

// From block/endpoint.go
const (
    NETWORK  = "com.microstacks.block.network"
    SHARED   = "shared"
    ENDPOINT = "com.microstacks.block.endpoint"
)

// From docker/docker.go
const (
    GATEWAY = "microstacks/router"
    SHARED  = "shared"
    SOCKET  = "/var/run/docker.sock"
)
```

---

## 9. Private Helper Functions

Private functions should still follow single-word naming where possible.

### ✅ GOOD: Single-Word Private Functions
```go
// From docker/docker.go
func (client Docker) commit() (block.Block, error)
func (current Docker) links() (Docker, error)
func (parent Docker) tree(services map[string]service, spec ...block.Template) (Docker, error)

// From block/spec.go
func (instance block) spec() *specs
```

### 🔄 REFACTOR: Multi-Word Private Functions
```go
// If you write:
func validateAndProcess()
func buildAndApply()

// Break into separate functions:
func validate()
func process()
func build()
func apply()
```

---

## 10. Method Chaining and Fluent APIs

### ✅ GOOD: Single-Word Chainable Methods
```go
// From block/block.go - Clean option chaining
block.New(
    gateway,
    block.Path(block.ROOT),
    block.Network(networkID),
)

// From router/router.go
options = append(options, block.Rank(1), block.Kind(block.ROUTER))
router := block.New(image, options...)

// From block/spec.go
return block.Spec(templates...).Apply(docker)
```

---

## Design Principles Summary

### The Single-Word Test
**If you can't name it with a single meaningful word, your code is too complex.**

When you struggle to name something:
1. **Ask**: "What is this *really* doing?" (One thing only)
2. **If complex**: Break it into smaller, focused pieces
3. **Each piece**: Should have an obvious single-word name
4. **Still unclear**: Break down further or rethink the design

### Naming Hierarchy
1. **Most Important**: Functions and Types (public API)
2. **Important**: Variables and Parameters (readability)
3. **Important**: Receivers and Loop Variables (clarity)
4. **Context-Dependent**: Single letters acceptable for:
   - Trivial iterators when context is obvious
   - Mathematical operations (x, y, i, j)
   - Short-lived scopes (< 5 lines)

### Exception: Standard Go Conventions
Some abbreviations are acceptable when they're Go idioms:
- `ctx` for `context.Context` (widely accepted)
- `err` for error handling (universal convention)
- Single-letter receivers for very simple types (rare)

### Red Flags
Names that indicate design problems:
- `Manager`, `Handler`, `Controller` - What are they managing/handling?
- `Helper`, `Utility`, `Common` - Too vague, needs focus
- `Data`, `Info`, `Item` - Generic, lacks semantic meaning
- Multiple verbs: `GetAndSet`, `ValidateAndProcess` - Doing too much
- Prepositional phrases: `ConverterForBlocks` - Overly complex

---

## Examples of Good Refactoring

### Before: Complex, Multi-Word Names
```go
func buildTreeRecursiveWithOptionsAndValidation(
    parentPath string,
    services map[string]serviceDescriptor,
    opts builderOptions,
) error
```

### After: Simple, Single-Word Names
```go
// Broke into focused functions:
func (parent Docker) tree(services map[string]service, spec ...block.Template) (Docker, error)

// Where 'tree' clearly means "build tree recursively"
// Validation happens in Stack() which is called within tree()
// Options are passed as spec (templates)
```

### Before: Abbreviated Variables
```go
func process() {
    img := getImg()
    cfg := loadCfg()
    svc := newSvc(cfg, img)
    opts := svc.getOpts()
}
```

### After: Full-Word Variables
```go
func process() {
    image := image()
    config := load()
    service := create(config, image)
    options := service.options()
}
```

---

## 11. Type Assertions and Interface Design

**Avoid type assertions at all cost.** Type assertions indicate poor interface design or lack of proper abstraction.

### ❌ BAD: Using Type Assertions
```go
// Don't do this:
func (client Docker) Init(spec ...block.Template) (block.Block, error) {
    var domain string
    for _, template := range spec {
        if d, ok := template.(block.Domain); ok {  // Type assertion - BAD!
            domain = d.Root
            break
        }
    }
}
```

### ✅ GOOD: Proper Interface Design
```go
// Do this: Let templates apply themselves, then read from storage
func (client Docker) Init(spec ...block.Template) (block.Block, error) {
    // Apply specs to network
    net := &network{
        backend: client.backend,
        name:    SHARED,
    }

    // Let templates apply themselves
    for _, template := range spec {
        net, _ = template.Apply(net)  // Each template knows how to apply itself
    }

    // Read domain from network (defaults to localhost if not set)
    domain, _ := net.Domain()
}
```

### Why Avoid Type Assertions?

1. **Breaks Polymorphism**: You're checking concrete types instead of using interfaces
2. **Tight Coupling**: Code becomes coupled to specific types
3. **Hard to Extend**: Adding new types requires modifying existing code
4. **Design Smell**: Usually indicates missing abstraction or interface method
5. **Fragile**: Breaks when types change or new implementations added

### Alternative Approaches

Instead of type assertions, use:
- **Interface Methods**: Add methods to interfaces
- **Visitor Pattern**: Let objects apply themselves
- **Template Pattern**: Objects know their own behavior
- **Stored State**: Apply first, read from storage later

### Example Refactoring

**Before (Type Assertion):**
```go
func process(template Template) {
    if domain, ok := template.(Domain); ok {
        useDomain(domain.Root)
    }
    if env, ok := template.(Env); ok {
        useEnv(env.Key, env.Value)
    }
}
```

**After (Polymorphic):**
```go
func process(templates []Template) error {
    // Apply all templates to a block
    temp := block.New(manifest)
    for _, template := range templates {
        temp, err = template.Apply(temp)
        if err != nil {
            return err
        }
    }

    // Read results from block's labels/state
    domain := temp.Inspect().Labels[DOMAIN]
    // Use domain...
}
```

**Real Example from `docker.Init()`:**
```go
// Extract domain from spec by applying to temp block
temp := block.New(gateway, block.Path(block.ROOT))
for _, template := range spec {
    temp, err = template.Apply(temp)
    if err != nil {
        return nil, err
    }
}

// Read domain from block labels (no type assertion!)
domain := temp.Inspect().Labels[block.DOMAIN]
if domain == "" {
    domain = "localhost"
}
```

This pattern:
- ✅ Avoids type assertions completely
- ✅ Uses polymorphic `Apply()` method
- ✅ Reads results from block state
- ✅ Works with any template type

---

## 12. Block Chain Pattern

### Overview

The **Block Chain** is a core architectural pattern where blocks are wrapped in multiple layers, each adding specific functionality. This creates a chain of wrappers that delegate to each other, forming a powerful composition model.

### Structure

A typical block chain looks like:
```
Gateway{Router{Docker{*block}}}
```

Each wrapper:
- Embeds `block.Block` as an interface field
- Adds domain-specific behavior (routing, persistence, gateway logic)
- Delegates unknown methods to the embedded Block
- Preserves the complete chain when returning blocks

### Benefits

#### 1. Separation of Concerns
Each wrapper has a single responsibility:
- **`*block`**: Core block data and behavior
- **Router/Service/Component**: Type-specific templates and behavior
- **Docker**: Persistence to Docker Swarm
- **Gateway**: Network gateway functionality

#### 2. Transparent Enhancement
Wrappers enhance blocks without changing their interface:
```go
// All of these are valid Blocks
var b block.Block
b = block.New(...)              // *block
b = router.Router{Block: b}     // Router-wrapped
b = docker.Docker{Block: b}     // Docker-wrapped
```

#### 3. Composable Behavior
Functionality composes naturally:
```go
// Router adds routing templates
router := Router{Block: baseBlock}
templates, _ := router.Templates()  // Includes router.Template

// Docker adds persistence
docker := Docker{Block: router}
docker.Stack(child)  // Persists to Docker Swarm

// Gateway adds network management
gateway := Gateway{Block: docker}
gateway.Init(domain)  // Creates network + persists
```

#### 4. Preserved Context Through Operations

The chain is preserved across operations:
```go
// When you navigate or fork blocks, wrappers are preserved
origin := root.Locate("test.demo.com")  // Returns Gateway{Router{Docker{*block}}}
forked := origin.Fork("staging")         // Fork operates on Router, persists via Docker
```

This is why `SetDomain` stores the **complete wrapped block** in `Map.block`:
```go
func SetDomain(b Block, domain string) error {
    m := &Map{
        block:  b,  // Store complete wrapper chain
        domain: domain,
    }
    b.spec().Map = m  // All wrappers delegate spec() to base *block
    // ...
}
```

#### 5. Type-Specific Behavior Preservation

Each wrapper type maintains its specific behavior:
```go
// Router.Templates() returns routing configuration
func (r Router) Templates() ([]block.Template, error) {
    templates, _ := r.Block.Templates()     // Get base templates
    templates = append(templates, Template{}) // Add router template
    return templates, nil
}

// Service.Templates() returns service configuration
func (s Service) Templates() ([]block.Template, error) {
    templates, _ := s.Block.Templates()       // Get base templates
    templates = append(templates, Template{}) // Add service template
    return templates, nil
}
```

When Fork calls `m.block.Templates()` on a Router-wrapped block, it gets Router-specific templates!

### How It Works

#### Method Delegation

Wrappers automatically delegate unknown methods to the embedded Block:
```go
type Router struct {
    block.Block  // Interface embedding
}

// Router overrides Templates
func (r Router) Templates() ([]Template, error) { ... }

// All other Block methods delegate automatically:
r.Stack(child)    // Calls r.Block.Stack(child)
r.Children()      // Calls r.Block.Children()
r.Inspect()       // Calls r.Block.Inspect()
```

#### Chain Traversal

The `spec()` method traverses the entire chain to reach the base `*block`:
```go
Gateway.spec() -> Router.spec() -> Docker.spec() -> block.spec() -> &specs
```

This is why `b.spec().Map = m` works for any wrapper - all delegate to the base block's specs.

#### Wrapper Construction

New wrappers are created during:
1. **Loading from Docker**: `tree()` wraps blocks in Docker, then applies type templates (Router, Service, etc.)
2. **Stack operations**: `Docker.Stack()` wraps the child in Docker before committing
3. **Initialization**: `Gateway.Init()` wraps the Docker block

Example from `docker.tree()`:
```go
// Wrap base block in Docker
docker := Docker{
    backend: parent.backend,
    domain:  parent.domain,
    Block:   base,
}

// Apply templates to create type wrapper: Router{Docker{*block}}
child, err := block.Spec(templates...).Apply(docker)

// Stack onto parent (preserves wrappers)
parent.Block.Stack(child)
```

### Key Insight: Wrapper Chain Preservation

The Block Chain pattern faces a challenge: **how to preserve the complete wrapper chain in references**?

#### Problem 1: Map.block Reference

When `SetDomain` creates a `Map`, it needs to store the block reference. If it only stored the bare `*block`, calling `Fork()` would lose wrapper-specific behavior:

```go
// WRONG: Store bare block
b.spec().Map = &Map{
    block:  unwrap(b),  // Loses Router wrapper!
    domain: domain,
}

origin.Fork("staging")
// Calls unwrapped block.Templates() - missing router.Template!
```

**Solution**: Store the complete wrapper chain using `spec()` delegation:
```go
// CORRECT: Store complete wrapper via Map
b.spec().Map = &Map{
    block:  b,  // Complete chain: Gateway{Router{Docker{*block}}}
    domain: domain,
}

origin.Fork("staging")
// Calls Router.Templates() - includes router.Template! ✅
```

#### Problem 2: Parent Reference

Similarly, the `Parent` field needs to contain the complete wrapper chain, not just the bare block. Otherwise operations on the parent lose Docker persistence.

**Solution**: Use `Reflect` template to preserve the wrapper:
```go
// Reflect template sets Self field to complete wrapper
type Reflect struct {
    Self Block
}

func (reflect Reflect) Apply(b Block) (Block, error) {
    b.spec().Self = reflect.Self
    return b, nil
}

// In Gateway.Apply, apply Reflect template after type wrapping
func (gateway Gateway) Apply(B block.Block) (block.Block, error) {
    // Wrap based on type
    switch B.Inspect().Type {
    case block.ROUTER:
        B = router.Router{Block: B}
    // ... other types
    }

    // Apply Reflect template to preserve complete chain
    B, _ = block.Reflect{Self: B}.Apply(B)
    return B, nil
}

// In block.Stack, use Self if available
if parent.spec().Self != nil {
    child.spec().Parent = parent.spec().Self  // Preserves complete wrapper
} else {
    child.spec().Parent = parent
}
```

This pattern ensures that:
1. ✅ `Map.block` stores complete wrapper (for Fork operations)
2. ✅ `Parent` stores complete wrapper (for Stack/Docker operations)
3. ✅ `Self` tracks the topmost wrapper (for reference preservation)
4. ✅ All done via `spec()` delegation - no type assertions or reflection

### Circular Import Avoidance Pattern

Go's import system prohibits circular dependencies, which creates a challenge for wrapper chains. Type wrappers like `Gateway`, `Router`, `Service`, and `Component` need to work together but cannot import each other.

#### The Problem

Consider this dependency graph:
```
block/      - Core Block interface
docker/     - imports block/ (Docker wrapper)
gateway/    - imports block/, docker/, router/, service/, component/
router/     - imports block/
service/    - imports block/
component/  - imports block/
```

If `docker/` needs to create Gateway-wrapped blocks, it cannot import `gateway/` because that would create a circular dependency (`docker → gateway → docker`).

#### The Solution: Template-Based Wrapping

Instead of direct imports, use the Template pattern to apply wrappers dynamically:

**1. Define wrappers as Templates:**
```go
// gateway/gateway.go
package gateway

type Gateway struct {
    block.Block
}

// Apply implements Template interface
// This is where the "magic" happens - Gateway decides what wrapper to use
func (gateway Gateway) Apply(B block.Block) (block.Block, error) {
    // Apply appropriate wrapper based on block type
    switch B.Inspect().Type {
    case block.GATEWAY:
        B = Gateway{Block: B}
    case block.ROUTER:
        B = router.Router{Block: B}     // Gateway imports router
    case block.COMPONENT:
        B = component.Component{Block: B}
    case block.SERVICE:
        B = service.Service{Block: B}
    }

    // Preserve complete wrapper chain in Self field
    B, _ = block.Reflect{Self: B}.Apply(B)
    return B, nil
}
```

**2. Pass wrapper as template argument:**
```go
// docker/docker.go
package docker

// Docker doesn't import gateway/, but accepts it as a template
func (client Docker) Init(domain string, spec ...block.Template) (block.Block, error) {
    // Create base block
    root := Docker{
        backend: client.backend,
        Block:   block.New(...),
    }

    // Apply user templates (including Gateway{})
    var wrapped block.Block = root
    for _, template := range spec {
        wrapped, _ = template.Apply(wrapped)
    }

    return wrapped, nil  // Returns Gateway{Docker{*block}}
}
```

**3. CLI/Hub passes the wrapper:**
```go
// hub/hub.go
package hub

import (
    "github.com/microstacks/stack/gateway"
    "github.com/microstacks/stack/docker"
)

func (hub Hub) Init(domain string) (block.Block, error) {
    // Pass Gateway as template - no circular import!
    return hub.docker.Init(domain, gateway.Gateway{})
}
```

#### How It Works

1. **Dependency Flow**: `hub → gateway → docker → block`
   - Only linear dependencies, no cycles
   - `docker` never imports `gateway`

2. **Runtime Wrapping**: Gateway template is passed at runtime
   - `docker.Init()` receives `gateway.Gateway{}` as a `block.Template`
   - Calls `template.Apply()` which wraps the block appropriately

3. **Type Switching**: Gateway.Apply() decides wrapping based on block type
   - Gateway blocks → `Gateway{Block: B}`
   - Router blocks → `router.Router{Block: B}`
   - Service blocks → `service.Service{Block: B}`
   - Component blocks → `component.Component{Block: B}`

4. **Chain Preservation**: Reflect template stores the complete chain
   - After wrapping, `block.Reflect{Self: B}.Apply(B)` preserves the wrapper
   - Subsequent operations (Parent references, Fork, etc.) work with complete chain

#### Benefits

1. ✅ **No Circular Imports**: All dependencies remain linear
2. ✅ **Type Safety**: Compile-time type checking preserved
3. ✅ **Extensibility**: New wrappers can be added without modifying core
4. ✅ **Testability**: Wrappers can be tested independently
5. ✅ **Composability**: Any template can wrap any block

#### Guidelines

1. **Accept Templates, Not Concrete Types**
   ```go
   // Good: Accepts any template
   func Init(domain string, spec ...block.Template) (block.Block, error)

   // Bad: Hardcodes wrapper type (creates circular import)
   func Init(domain string, gateway gateway.Gateway) (block.Block, error)
   ```

2. **Use Template.Apply() for Dynamic Wrapping**
   ```go
   // Template decides what wrapper to apply based on context
   func (gateway Gateway) Apply(b block.Block) (block.Block, error) {
       switch b.Inspect().Type {
       case block.ROUTER:
           return router.Router{Block: b}, nil
       // ... other types
       }
   }
   ```

3. **Always Use Reflect After Wrapping**
   ```go
   // After wrapping, preserve the complete chain
   B = SomeWrapper{Block: B}
   B, _ = block.Reflect{Self: B}.Apply(B)  // Stores complete chain
   ```

4. **Pass Templates from Top-Level Packages**
   ```go
   // CLI/Hub layer has all imports and passes templates down
   hub.Init(domain, gateway.Gateway{}, customTemplate{})
   ```

### Guidelines for Wrapper Implementation

1. **Embed Block as Interface**
   ```go
   type Wrapper struct {
       block.Block  // Interface, not *block
   }
   ```

2. **Override Only What You Need**
   ```go
   func (w Wrapper) Templates() ([]block.Template, error) {
       // Get base templates
       templates, err := w.Block.Templates()
       // Add wrapper-specific templates
       templates = append(templates, WrapperTemplate{})
       return templates, nil
   }
   ```

3. **Return Wrapped Types**
   ```go
   func (w Wrapper) Stack(child Block) (Block, error) {
       // Wrap child if needed
       wrapped := Wrapper{Block: child}
       // Delegate to base
       return w.Block.Stack(wrapped)
   }
   ```

4. **Preserve the Chain**
   Never unwrap blocks unless absolutely necessary. Operations should work on the complete chain.

### Example: Logger Wrapper

A Logger wrapper can be inserted anywhere in the chain to log operations without changing any code:

```go
package logger

import (
    "fmt"
    "github.com/microstacks/stack/block"
)

// Logger wraps a block and logs all operations
type Logger struct {
    block.Block
    prefix string  // Optional prefix for log messages
}

// New creates a Logger wrapper
func New(b block.Block, prefix string) Logger {
    return Logger{
        Block:  b,
        prefix: prefix,
    }
}

// Stack logs and delegates
func (l Logger) Stack(child block.Block, templates ...block.Template) (block.Block, error) {
    fmt.Printf("[%s] Stack: child=%s, templates=%d\n",
        l.prefix, child.Inspect().Name, len(templates))

    result, err := l.Block.Stack(child, templates...)

    if err != nil {
        fmt.Printf("[%s] Stack ERROR: %v\n", l.prefix, err)
    } else {
        fmt.Printf("[%s] Stack SUCCESS: %s\n", l.prefix, result.Inspect().Path)
    }

    return result, err
}

// Fork logs and delegates
func (l Logger) Fork(name string, templates ...block.Template) (block.Block, error) {
    fmt.Printf("[%s] Fork: name=%s, templates=%d\n",
        l.prefix, name, len(templates))

    result, err := l.Block.Fork(name, templates...)

    if err != nil {
        fmt.Printf("[%s] Fork ERROR: %v\n", l.prefix, err)
    } else {
        fmt.Printf("[%s] Fork SUCCESS: %s\n", l.prefix, result.Inspect().Path)
    }

    return result, err
}

// Templates logs and delegates
func (l Logger) Templates() ([]block.Template, error) {
    templates, err := l.Block.Templates()
    fmt.Printf("[%s] Templates: count=%d\n", l.prefix, len(templates))
    return templates, err
}

// Children logs and delegates
func (l Logger) Children() ([]block.Block, error) {
    children, err := l.Block.Children()
    fmt.Printf("[%s] Children: count=%d\n", l.prefix, len(children))
    return children, err
}
```

**Usage - Insert Anywhere in the Chain:**

```go
// Option 1: Wrap the entire chain
root := hub.Locate("demo.com")                    // Gateway{Router{Docker{*block}}}
logged := logger.New(root, "ROOT")                // Logger{Gateway{Router{Docker{*block}}}}
logged.Fork("staging")                            // Logs all fork operations

// Option 2: Wrap just Docker layer for persistence debugging
docker := docker.Docker{Block: base}
logged := logger.New(docker, "DOCKER")            // Logger{Docker{*block}}
router := router.Router{Block: logged}            // Router{Logger{Docker{*block}}}
// Now all Docker operations are logged

// Option 3: Wrap specific blocks selectively
origin := root.Locate("test.demo.com")
if needsLogging(origin) {
    origin = logger.New(origin, "TEST-DEBUG")
}
origin.Stack(child)  // Logged only for this block
```

**Output Example:**
```
[ROOT] Fork: name=staging, templates=0
[ROOT] Templates: count=17
[ROOT] Stack: child=staging, templates=17
[ROOT] Stack SUCCESS: /staging
[ROOT] Fork SUCCESS: /staging
```

**Benefits:**
- ✅ **Non-invasive**: Add logging without modifying existing code
- ✅ **Flexible**: Insert at any layer of the chain
- ✅ **Selective**: Log only specific blocks or operations
- ✅ **Composable**: Combine with other wrappers seamlessly
- ✅ **Production-ready**: Enable/disable based on environment

This demonstrates the power of the Block Chain pattern - you can add cross-cutting concerns (logging, metrics, caching, etc.) by simply wrapping blocks at any level.

### Related Patterns

This pattern combines with:
- **Block as Template** (§13): Blocks implement Template interface for composable modifications
- **Embedding Over Member Fields** (§14): The Block field is embedded, enabling automatic delegation
- **Pointer Embedding** (§14.1): Block is an interface, so no pointer/value distinction
- **Interface Segregation**: Each wrapper only overrides what it needs

### Context Propagation Through Blocks

**Apply block-specific context at each layer instead of passing it as parameters.** This allows inner layers to access context from the block itself, reducing parameter count and improving composability.

#### The Principle

When a function needs context (domain, network, gateway, etc.), **set it on the block before passing to inner layers** rather than passing it as explicit parameters. Inner layers can then access this context via `block.Inspect()` or interface methods.

#### Example: Seed Pattern

**❌ BAD: Passing context as parameters**
```go
// Backend interface with domain parameter
type Backend interface {
    Seed(domain string, child block.Block, templates ...block.Template) (block.Block, error)
}

// Gateway delegates with domain
func (gateway Gateway) Seed(child block.Block, templates ...block.Template) (block.Block, error) {
    return gateway.Backend.Seed(gateway.Name, child, templates...)  // Passing domain
}

// Docker.Seed must fetch gateway again to get network
func (client Docker) Seed(domain string, child block.Block, ...) (block.Block, error) {
    wrapper, _ := client.Gateway(domain)  // Redundant lookup!
    networkID := wrapper.Inspect().Network
    // ...
}
```

**✅ GOOD: Setting context on the block**
```go
// Backend interface without domain parameter
type Backend interface {
    Seed(child block.Block, templates ...block.Template) (block.Block, error)
}

// Gateway sets context on child before passing
func (gateway Gateway) Seed(child block.Block, templates ...block.Template) (block.Block, error) {
    // Apply network and gateway TO THE BLOCK
    child = block.Network(gateway.Network())(child)
    child = block.Gateway(gateway)(child)

    return gateway.Backend.Seed(child, templates...)  // No domain parameter needed
}

// Docker.Seed reads context from block
func (client Docker) Seed(child block.Block, ...) (block.Block, error) {
    networkID := child.Inspect().Network  // Already set by Gateway.Seed!
    // ...
}
```

#### Benefits

1. **Fewer Parameters**: Methods take 0-1 mandatory parameters (follows §2 API Design)
2. **No Redundant Lookups**: Context is set once at the appropriate layer
3. **Templates Access Context**: Applied templates can access domain/network via `target.Inspect()`
4. **Layer Responsibility**: Each layer sets what it knows (Gateway knows domain, sets network)
5. **Implicit Domain Scoping**: Gateway is already domain-scoped, no need to pass domain

#### When to Apply This Pattern

Use context propagation when:
- ✅ A parameter is known at an outer layer (Gateway knows domain)
- ✅ Inner layers need the same context (Docker needs network from domain)
- ✅ Templates need access to the context
- ✅ The context naturally belongs on the block (network, gateway, parent)

Keep as parameter when:
- ❌ The value varies per call and isn't block-specific
- ❌ The value doesn't make sense as block metadata
- ❌ Setting on block would require complex cleanup

#### Guidelines

1. **Set Context Before Delegating**
   ```go
   func (gateway Gateway) Seed(child block.Block, ...) {
       child = block.Network(gateway.Network())(child)  // Set BEFORE
       child = block.Gateway(gateway)(child)            // delegating to
       return gateway.Backend.Seed(child, ...)          // inner layer
   }
   ```

2. **Read Context From Block**
   ```go
   func (client Docker) Seed(child block.Block, ...) {
       networkID := child.Inspect().Network  // Read FROM block
       gateway := child.Inspect().Gateway    // not from parameters
   }
   ```

3. **Templates Get Context Automatically**
   ```go
   func (router Router) Apply(target block.Block) (block.Block, error) {
       spec := target.Inspect()
       gateway := spec.Gateway              // Context available!
       domain := gateway.Domain()           // Can access domain
       // Generate routing labels using domain
   }
   ```

4. **Order Matters: Set Before Apply**
   ```go
   // Set network/gateway BEFORE applying templates
   child = block.Network(networkID)(child)
   child = block.Gateway(gateway)(child)

   // NOW templates can access the context
   for _, template := range templates {
       child, _ = template.Apply(child)  // template.Apply can read child.Inspect().Gateway
   }
   ```

This pattern ensures that **context flows through the block chain naturally**, each layer adding what it knows, and inner layers reading what they need.

---

## 13. Block as Template Pattern

### Overview

The **Block as Template** pattern is a powerful architectural approach where blocks themselves implement the `Template` interface through their `Apply(Block) (Block, error)` method. This enables blocks to be passed directly as templates in operations like `Stack()`, eliminating the need for separate template structs and simplifying the codebase significantly.

### Core Concept

Every block implements the Template interface:
```go
type Block interface {
    // ... other methods
    Apply(Block) (Block, error)  // Blocks ARE templates
}
```

This means any block can be used to configure another block, walking the wrapper chain and applying type-specific behavior.

### Benefits

#### 1. Eliminates Duplicate Template Structs
**Before** (separate templates):
```go
// router/router.go
type Router struct {
    block.Block
}

type Template struct {
    // Separate struct for template logic
}

func (t Template) Apply(target block.Block) (block.Block, error) {
    // Generate Traefik routing labels
    // ...
}
```

**After** (block as template):
```go
// router/router.go
type Router struct {
    block.Block
}

func (router Router) Apply(target block.Block) (block.Block, error) {
    // Walk embedded chain first
    if router.Block != nil {
        target, err = router.Block.Apply(target)
    }

    // Generate Traefik routing labels
    // ...
    return target, nil
}
```

#### 2. Enables Block Copying via Templates
The pattern shines when copying blocks:
```go
// cli/cp/cp.go - Clone function
func Clone(source block.Block, parent block.Block, name string) (block.Block, error) {
    // Gather templates from source
    var templates []block.Template
    templates = append(templates, source.Env()...)
    templates = append(templates, source.Volumes()...)

    // Create new block
    child := block.New(
        source.Inspect().Image,  // Image artifact (no inspection)
        block.Tag(name),
    )

    // Apply source block AS template - preserves wrapper chain!
    templates = append(templates, source)

    // Stack applies all templates including source structure
    return parent.Stack(child, templates...)
}
```

When `source` is a `Router{Docker{*block}}`, applying it as a template walks the chain and reconstructs the same wrapper structure on the target.

#### 3. Idempotent Apply Methods
Blocks can detect if they've already been applied:
```go
// router/router.go
func (router Router) Apply(target block.Block) (block.Block, error) {
    // Walk embedded chain first
    if router.Block != nil {
        target, err = router.Block.Apply(target)
        if err != nil {
            return nil, err
        }
    }

    // Check if routing labels already exist (idempotent)
    spec := target.Inspect()
    if _, exists := spec.Labels[routingKey]; exists {
        return target, nil  // Already applied, skip
    }

    // Generate routing labels
    return block.Spec(
        block.Label{Key: routingKey, Value: routingValue},
        // ... more labels
    ).Apply(target)
}
```

This enables the same code path for:
- Initial block creation (applies labels)
- Reconstruction from Docker (skips labels, already exist)
- Copying (preserves labels from source)

#### 4. Polymorphic Template Application
Stack() can handle any combination of templates:
```go
// block/block.go
func (parent block) Stack(child Block, spec ...Template) (Block, error) {
    // ...

    // Get target specs
    target := child.spec()

    // Apply artifact template (Image or Manifest)
    if target.Artifact != nil {
        spec = append(spec, target.Artifact)
    }

    // Apply all templates polymorphically
    for _, template := range spec {
        child, err = template.Apply(child)
        if err != nil {
            return nil, err
        }
    }

    // child now has complete configuration
    return parent.commit(child)
}
```

Templates can be:
- **Simple data**: `block.Env`, `block.Volume`, `block.Label`
- **Artifacts**: `block.Image` (no-op), `block.Manifest` (Docker inspection)
- **Blocks**: `Router`, `Component`, `Service` (wrapper reconstruction)
- **Functions**: `block.Modify` function type

### Pattern in Action

#### Example 1: Creating a Router
```go
// map command - creates router with Manifest
parent.Stack(
    router.Block(
        block.Manifest{Image: block.From("nginx:latest")},
        block.Tag("api"),
    ),
    block.Env{Key: "LOG_LEVEL", Value: "debug"},
)
```

**What happens:**
1. `router.Block()` creates base block with `block.New(manifest, ...)`
2. Wraps in `Router{Block: base}`
3. `Stack()` applies templates:
   - `manifest.Apply()` → inspects Docker image, applies Dockerfile templates
   - `child.Apply()` (Router) → walks chain, generates Traefik labels
   - `block.Env` → adds environment variable

#### Example 2: Copying a Router
```go
// cp command - copies router preserving structure
source := root.Locate("/api")  // Returns Router{Docker{*block}}
templates := []block.Template{
    block.Env{Key: "LOG_LEVEL", Value: "info"},
    source,  // Source block AS template!
}

child := block.New(
    source.Inspect().Image,  // Image artifact (no inspection)
    block.Tag("api-staging"),
)

copied, _ := parent.Stack(child, templates...)
```

**What happens:**
1. `block.New()` creates bare block with Image artifact
2. `Stack()` applies templates:
   - `image.Apply()` → no-op (Image, not Manifest)
   - `block.Env` → adds environment variable
   - `source.Apply()` → walks Router{Docker{*block}} chain:
     - `Docker.Apply()` wraps target in Docker
     - `Router.Apply()` wraps in Router, generates labels (idempotent)
3. Result: `Router{Docker{*block}}` with same structure as source

#### Example 3: Linking Blocks
```go
// link command - creates routing reference
reference := root.Locate("/api")
parent.Stack(
    link.Block(reference, block.Tag("api-alias")),
)
```

**What happens:**
1. `link.Block()` creates base, wraps in `Link{Block: base}`
2. Sets reference to original block
3. `Stack()` applies `link.Apply()`:
   - Walks embedded chain
   - Adds link-specific labels
4. Result: Lightweight routing reference

### Implementation Guidelines

#### 1. Always Walk the Embedded Chain First
```go
func (wrapper Wrapper) Apply(target block.Block) (block.Block, error) {
    // CRITICAL: Walk embedded chain first
    if wrapper.Block != nil {
        var err error
        target, err = wrapper.Block.Apply(target)
        if err != nil {
            return nil, err
        }
    }

    // Then apply wrapper-specific logic
    // ...
    return target, nil
}
```

#### 2. Make Apply Methods Idempotent
Check if configuration already exists:
```go
func (router Router) Apply(target block.Block) (block.Block, error) {
    // ... walk chain ...

    // Check if already applied
    spec := target.Inspect()
    if _, exists := spec.Labels[routingKey]; exists {
        return target, nil  // Skip, already configured
    }

    // Apply configuration
    // ...
}
```

#### 3. Base Block Apply is No-Op
The base block's Apply should do nothing:
```go
// block/block.go
func (instance block) Apply(target Block) (Block, error) {
    // Base block: no-op
    // Type wrappers override this
    return target, nil
}
```

#### 4. Use block.Spec() for Error Handling
Apply multiple templates with proper error propagation:
```go
return block.Spec(
    block.Label{Key: "key1", Value: "value1"},
    block.Label{Key: "key2", Value: "value2"},
    block.Virtualize{Root: root},
).Apply(target)
```

### Comparison with Other Patterns

#### vs. Builder Pattern
**Builder** (NOT used):
```go
builder := router.Block(manifest).
    WithEnv("KEY", "value").
    WithLabel("label", "value").
    Build()
```

**Block as Template** (USED):
```go
router := router.Block(manifest, block.Tag("api"))
parent.Stack(router,
    block.Env{Key: "KEY", Value: "value"},
    block.Label{Key: "label", Value: "value"},
)
```

Benefits:
- ✅ Templates can be gathered and reused
- ✅ Same template list for creation and copying
- ✅ Composable: templates from multiple sources

#### vs. Separate Template Structs
**Separate Templates** (NOT used):
```go
type Router struct { block.Block }
type RouterTemplate struct { ... }  // Separate!

func (t RouterTemplate) Apply(b block.Block) (block.Block, error) {
    // Duplicate configuration logic
}
```

**Block as Template** (USED):
```go
type Router struct { block.Block }

func (r Router) Apply(b block.Block) (block.Block, error) {
    // Configuration logic in one place
}
```

Benefits:
- ✅ Single source of truth
- ✅ No duplicate structs
- ✅ Block knows how to configure itself

### Common Patterns

#### Pattern 1: Artifact Polymorphism
```go
// Image: no Docker inspection (fast)
artifact := block.From("nginx:latest")
block.New(artifact, opts...)

// Manifest: with Docker inspection (applies Dockerfile config)
artifact := block.Manifest{Image: block.From("nginx:latest")}
block.New(artifact, opts...)
```

#### Pattern 2: Template Gathering for Copy
```go
func Clone(source block.Block) block.Block {
    spec := source.Inspect()

    // Gather templates
    var templates []block.Template
    for _, env := range spec.Envs {
        templates = append(templates, env)
    }
    // ... gather volumes, endpoints, etc.

    // Add source AS template (preserves structure)
    templates = append(templates, source)

    // Create and stack
    child := block.New(spec.Image, block.Tag(name))
    return parent.Stack(child, templates...)
}
```

#### Pattern 3: Chain Walking
```go
func (wrapper Wrapper) Apply(target block.Block) (block.Block, error) {
    // Walk: Gateway -> Router -> Docker -> *block
    if wrapper.Block != nil {
        target, _ = wrapper.Block.Apply(target)
    }

    // Apply wrapper-specific config
    // ...

    return target, nil
}
```

### Key Insights

1. **Blocks are Self-Describing**: A block knows how to configure another block with the same structure
2. **Copying is Template Application**: Source block applied as template = structure preservation
3. **Idempotency Enables Reuse**: Same Apply() for creation, reconstruction, and copying
4. **Chain Walking is Automatic**: Embedded blocks handle their own application
5. **Type-Safe and Composable**: Interface-based, no reflection or type assertions

### Anti-Patterns to Avoid

❌ **Don't create separate template structs**:
```go
// BAD
type RouterTemplate struct { ... }
```

❌ **Don't skip chain walking**:
```go
// BAD - doesn't walk embedded chain
func (r Router) Apply(target block.Block) (block.Block, error) {
    // Missing: r.Block.Apply(target)
    // Directly generates labels
}
```

❌ **Don't ignore idempotency**:
```go
// BAD - always generates labels even if they exist
func (r Router) Apply(target block.Block) (block.Block, error) {
    // Missing: check if labels already exist
    // Always generates, causes duplicates
}
```

### Related Patterns

- **Block Chain Pattern** (§12): Blocks are wrapped in layers, Apply walks the chain
- **Embedding Over Member Fields** (§14): Interface embedding enables automatic delegation
- **Template Pattern** (GoF): Objects know how to configure themselves

---

## 14. Embedding Over Member Fields

**Prefer embedding types over using them as member fields** when you want to expose their API transparently. This provides clean API access without manual delegation.

### Design Pattern: Transitive Embedding

Embedding allows transparent method propagation through type composition. This is especially powerful with **transitive embedding** where methods propagate through multiple levels.

### ✅ GOOD: Embedding for Transparent API

```go
// From block/spec.go and block/block.go
type specs struct {
    *Map  // ← Embedded Map for Vector functionality
    Type      string
    Name      string
    // ... other fields
}

type block struct {
    *specs  // ← specs is embedded
}

// Result: block automatically has all Map methods!
// - Locate(address string) (Block, error)
// - Domain() string
// - Fork(name string, templates ...Template) (Block, error)
// No delegation needed!
```

### ❌ BAD: Member Field Requiring Delegation

```go
// Don't do this:
type block struct {
    vectorMap *Map  // ← Field, not embedded
    *specs
}

// Now you need delegation for every method:
func (instance block) Locate(address string) (Block, error) {
    return instance.vectorMap.Locate(address)  // Manual delegation
}

func (instance block) Domain() string {
    return instance.vectorMap.Domain()  // Manual delegation
}

func (instance block) Fork(name string, templates ...Template) (Block, error) {
    return instance.vectorMap.Fork(name, templates...)  // Manual delegation
}

// Lots of boilerplate code!
```

### Benefits of Embedding

1. **No Delegation Code**: Methods available automatically through embedding
2. **Transitive Propagation**: `block` → `*specs` → `*Map` means block gets Map methods
3. **Cleaner Code**: Less boilerplate, fewer lines of code
4. **Transparent API**: Callers don't need to know about internal structure
5. **Single Implementation**: Methods implemented once in the embedded type

### When to Use Embedding

Use embedding when:
- ✅ You want to expose all (or most) methods of the embedded type
- ✅ The embedded type represents core functionality
- ✅ You want callers to treat the outer type AS the embedded type
- ✅ You need transitive method access through multiple levels

### When to Use Member Fields

Use member fields when:
- ❌ You only want to expose a few methods (selective API)
- ❌ You need to hide the embedded type's methods
- ❌ The field represents data/state, not behavior
- ❌ You want to prevent accidental method conflicts

### Real Example: Vector Functionality

**Before (Member Field):**
```go
type block struct {
    vectorMap *Map  // ← Member field
    *specs
}

// Need 4 delegation methods:
func (b block) Locate(addr string) (Block, error) {
    return b.vectorMap.Locate(addr)
}
func (b block) Address() (string, error) {
    return b.vectorMap.Address()
}
func (b block) Domain() string {
    return b.vectorMap.Domain()
}
func (b block) Fork(name string, tmpl ...Template) (Block, error) {
    return b.vectorMap.Fork(name, tmpl...)
}
```

**After (Embedding):**
```go
type specs struct {
    *Map  // ← Embedded in specs
    // ... fields
}

type block struct {
    *specs  // ← specs embedded in block
}

// No delegation needed! All Map methods available automatically.
// Only override if you need custom behavior:
func (b block) Address() (string, error) {
    // Custom initialization logic
    if b.Map == nil {
        b.Map = &Map{block: b, domain: "localhost"}
    }
    return b.Map.Address()
}
```

### Pattern: Embedding in Intermediate Types

A powerful pattern is embedding in an intermediate type (like `specs`) that's then embedded in the final type. This allows:

```go
// Intermediate type with embedded functionality
type specs struct {
    *Map  // ← Functionality embedded here
    // Data fields
    Type   string
    Name   string
    Labels map[string]string
}

// Final type embeds intermediate
type block struct {
    *specs  // ← Inherits both Map methods and spec fields
}

// Result:
// - block.Locate() → specs.Map.Locate() (transitive)
// - block.Domain() → specs.Map.Domain() (transitive)
// - block.Fork() → specs.Map.Fork() (transitive)
// - block.Type, block.Name, block.Labels (from specs)
```

### Avoiding Shadowing

**Critical**: Remove duplicate fields/methods when embedding to avoid shadowing:

```go
// ❌ BAD: Field shadows method
type specs struct {
    *Map
    Domain string  // ← Shadows Map.Domain() method!
}

// ✅ GOOD: Remove duplicate field
type specs struct {
    *Map  // Provides Domain() method
    // Domain field removed - no shadowing
}
```

When a struct has both a field and an embedded method with the same name, the **field takes precedence**, breaking the transparent API.

### Pointer Embedding vs Value Embedding

**Always prefer pointer embedding (`*Type`) over value embedding (`Type`)** for behavioral types. Pointer embedding provides critical advantages for state management and code simplification.

#### ✅ GOOD: Pointer Embedding

```go
type specs struct {
    *Map  // ← Pointer embedding
    Type string
    Name string
}

type block struct {
    *specs  // ← Pointer embedding
}
```

#### ❌ BAD: Value Embedding

```go
type specs struct {
    Map  // ← Value embedding (creates issues)
    Type string
    Name string
}
```

#### Why Pointer Embedding is Better

**1. State Preservation Across Copies**

When the enclosing type is copied (which happens frequently with interface values), pointer embedding ensures state is shared:

```go
// Pointer embedding preserves state
type block struct {
    *Map  // ← Single shared instance
}

func example() {
    b1 := &block{Map: &Map{domain: "localhost"}}
    b2 := *b1  // Copy the block

    // b1 and b2 share the SAME Map instance
    b2.Map.domain = "production"
    fmt.Println(b1.Map.domain)  // "production" - state shared!
}
```

```go
// Value embedding creates separate copies
type block struct {
    Map  // ← Value copy on each block copy
}

func example() {
    b1 := block{Map: Map{domain: "localhost"}}
    b2 := b1  // Copy the block

    // b1 and b2 have DIFFERENT Map instances
    b2.Map.domain = "production"
    fmt.Println(b1.Map.domain)  // "localhost" - state NOT shared
}
```

**2. Real-World Benefit: Interface Passing**

In our codebase, blocks are frequently passed through interfaces, which involves copying:

```go
func (parent block) Stack(child Block, spec ...Template) (Block, error) {
    // child.Stack() returns a Block interface value
    // Behind the scenes, this may involve copying
    child, err = parent.Stack(child)

    // With pointer embedding (*Map):
    // ✅ child's Map state is preserved across all operations
    // ✅ Domain settings remain consistent
    // ✅ Navigation history maintained

    // With value embedding (Map):
    // ❌ Each copy gets a new Map
    // ❌ Domain resets on each copy
    // ❌ State management becomes nightmare
}
```

**3. Initialization Simplicity**

Pointer embedding requires initialization only once:

```go
// Pointer embedding - initialize once
b := &block{
    specs: &specs{
        Map: &Map{block: b, domain: "localhost"},  // ← Set once
    },
}
// All copies of b share this Map - no re-initialization needed

// Value embedding - must ensure state consistency
b := block{
    specs: specs{
        Map: Map{...},  // ← Must copy state correctly on every operation
    },
}
// Every copy needs careful state management
```

**4. Memory Efficiency**

```go
// Pointer embedding - single Map allocation
type block struct {
    *Map  // ← One Map instance referenced by all copies
}

// 1000 block copies = 1 Map instance (8 bytes pointer × 1000)
// Total: ~8KB for pointers

// Value embedding - Map copied each time
type block struct {
    Map  // ← Map struct is ~100 bytes
}

// 1000 block copies = 1000 Map instances
// Total: ~100KB for copied Maps
```

**5. Method Receiver Semantics**

Pointer embedding works naturally with Go's method semantics:

```go
// With pointer embedding
func (m *Map) Fork(name string, templates ...Template) (Block, error) {
    // Can modify m.domain, m.block freely
    // Changes persist across all references
    return m.copy(name, templates...)
}

// ✅ Works perfectly through embedding:
block.Fork("prod")  // Calls (*Map).Fork, modifies shared state

// With value embedding, you'd need:
func (m Map) Fork(name string, templates ...Template) (Block, error) {
    // ❌ Cannot modify m.domain - receiver is a copy
    // ❌ Would need pointer receiver but breaks embedding
}
```

**6. Nil-Safety and Lazy Initialization**

Pointer embedding allows elegant lazy initialization:

```go
type block struct {
    *Map
}

func (b block) Address() (string, error) {
    // Can check for nil and initialize lazily
    if b.Map == nil {
        b.Map = &Map{block: b, domain: "localhost"}
    }
    return b.Map.Address()
}

// Value embedding doesn't allow this pattern -
// you always have a value (possibly zero value)
```

### Real Example: Why Pointer Embedding Matters

**Scenario**: Forking blocks creates copies multiple times

```go
func (m *Map) Fork(name string, templates ...Template) (Block, error) {
    // Creates new block
    newBlock := New(sourceSpec.Image, Tag(name))

    // Applies templates (may involve internal copying)
    for _, template := range templates {
        newBlock, err = template.Apply(newBlock)  // ← May copy newBlock
    }

    // Stacks on parent (involves copying)
    newBlock, err = parent.Stack(newBlock)  // ← Copies newBlock

    // With *Map embedding:
    // ✅ All copies share the same Map instance
    // ✅ Domain settings preserved throughout
    // ✅ No state synchronization needed

    // With Map embedding:
    // ❌ Each operation creates a new Map copy
    // ❌ Domain settings may be lost
    // ❌ Need complex state synchronization
}
```

### Summary

**Embedding Pattern:**
1. Embed types when you want transparent API access
2. Use transitive embedding for multi-level method propagation
3. **Use pointer embedding (`*Type`) to preserve state across copies**
4. Remove duplicate fields to avoid shadowing
5. Override methods only when custom behavior is needed
6. Results in cleaner, more maintainable code

**Pointer embedding advantages:**
- ✅ State preserved across copies (critical for interfaces)
- ✅ Single source of truth for shared state
- ✅ Memory efficient (single instance referenced)
- ✅ Simpler initialization and state management
- ✅ Natural method receiver semantics
- ✅ Enables lazy initialization patterns

**This pattern reduces boilerplate and creates more elegant APIs through Go's composition features.**

---

## 15. Option as Template Pattern

### Overview

`Option` is the low-level functional type used to configure a single field on a block at construction time:

```go
type Option func(Block) Block
```

`Template` is the higher-level interface used wherever blocks are created, composed, or modified through variadic spec arguments:

```go
type Template interface {
    Apply(Block) (Block, error)
}
```

Because `Option` implements `Template` via an `Apply` method, **every `Option` can appear in any `Template` slot**. No wrapper struct is needed just to pass a simple property.

```go
// Apply satisfies Template, allowing any Option to be passed in variadic spec arguments.
func (option Option) Apply(target Block) (Block, error) {
    if option == nil {
        return nil, fmt.Errorf("nil option")
    }
    return option(target), nil
}
```

### The Problem It Solves

Before this pattern, `Option` and `Template` were two separate worlds:

```go
// Options only work with block.New:
block.New(image, block.Network(id), block.Scale(3))

// Templates only work with Init/Stack/Seed:
h.Init(domain, block.VPN{Authkey: key}, block.Label{Key: "env", Value: "prod"})
```

To pass a simple property (like a network ID) through an `Init` spec, you had to either:
1. Create a dedicated one-off wrapper struct, or
2. Store it in a label and type-assert it out later

Both violate the guidelines (§11 – no type assertions; §3 – no single-purpose wrapper types).

### After: One Unified Interface

`Option` satisfies `Template`, so options flow freely into any variadic spec:

```go
// --join flag: read the network id from the source gateway, pass directly into Init
source, _ := h.Gateway("localhost")
network := source.Block.Inspect().Network
h.Init("example.com", block.Network(network))   // Option used as Template
```

No wrapper struct. No intermediate label. No type assertion.

### Examples

#### 1. Shared Swarm network (`--join`)

```go
// cli/initialize/initialize.go
join := context.String("join")
if join != "" {
    source, _ := h.Gateway(join)
    network := source.Block.Inspect().Network
    spec = append(spec, block.Network(network))  // Option as Template
}
h.Init(domain, spec...)
```

`block.Network` returns an `Option`. It is appended to `[]block.Template` and applied
by `Docker.Init` in its template loop — no separate struct required.

#### 2. Pre-set replicas at init time

```go
h.Init("example.com",
    block.Manifest{Image: block.Image{Name: "myapp", Version: "v2"}},
    block.Scale(3),   // Option as Template — sets replica count
)
```

#### 3. Mixing Options and Templates freely

```go
h.Init("example.com",
    block.Manifest{Image: block.Image{Name: "gateway", Version: "latest"}},  // Template
    block.Network(sharedNetworkID),   // Option as Template
    block.Scale(2),                   // Option as Template
    block.VPN{Authkey: key},          // Template
    block.Label{Key: "region", Value: "us-east"},  // Template
)
```

All values are applied in order through a single loop — no branching, no type switching.

#### 4. `block.New` vs `h.Init` — same vocabulary

```go
// block.New uses options directly
child := block.New(image, block.Network(id), block.Scale(2))

// h.Init uses templates — but Options work there too
h.Init(domain, block.Network(id), block.Scale(2))
```

The same `block.Network` and `block.Scale` calls work in both contexts. Callers never
need to know which "world" they are targeting.

### Rules

1. **`Option` for single-field mutations** — use when there is no state beyond the value itself.
2. **`Template` struct for multi-field or behavioural logic** — use `Env{}`, `VPN{}`, `Manifest{}`, etc. when the template carries its own fields or inspects Docker images.
3. **Never create a wrapper struct just to pass a scalar** — if you write `type Attach struct { Network string }` solely to forward one value into `Init`, you need `block.Network(id)` instead.
4. **Options already have `Apply`** — do not re-wrap them; just pass the result of `block.Network(id)`, `block.Scale(n)`, etc. directly into the spec slice.

### Anti-Pattern to Avoid

```go
// ❌ BAD: wrapper struct for a scalar value
type Attach struct {
    Network string
}
func (a Attach) Apply(b Block) (Block, error) {
    return block.Network(a.Network)(b), nil
}

// ✅ GOOD: use the Option directly
spec = append(spec, block.Network(id))
```

---

## Enforcement

This is not just a style preference—it's a **design principle**. Code reviews should reject:
1. Abbreviated variable/parameter names (except Go idioms)
2. Multi-word function names (unless breaking them is truly worse)
3. Generic names like `data`, `info`, `manager`, `handler`
4. Type names that don't clearly express their single responsibility
5. **Type assertions (except in very rare, justified cases)**

**Remember**: If naming is hard, the design is wrong. If type assertions are needed, the interface design is wrong. Good names and clean abstractions emerge naturally from good design.
