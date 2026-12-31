package exec

import (
	"io"
	"strings"

	"github.com/pkg/errors"

	"github.com/nikolalohinski/gonja/v2/config"
	"github.com/nikolalohinski/gonja/v2/loaders"
	"github.com/nikolalohinski/gonja/v2/nodes"
)

// childDiscardWriter is a sentinel io.Writer used while executing top-level
// statements of child templates (templates with Parent != nil). Any renderer
// writing directly to it suppresses top-level data/output evaluation and block
// execution; constructs that capture into their own buffer (macros, block-set,
// filter, call, self) swap Output to a real buffer and render normally.
type childDiscardWriter struct{}

func (childDiscardWriter) Write(p []byte) (int, error) { return len(p), nil }

type renderState struct {
	globals *Context
	imports map[string]bool // Modules currently being initialized in this render.
}

// Renderer is a node visitor in charge of rendering
type Renderer struct {
	Config      *config.Config
	Environment *Environment
	Loader      loaders.Loader
	Template    *Template
	RootNode    *nodes.Template
	Output      io.Writer

	render  *renderState
	exports map[string]bool // Non-nil only at the top level of a module.
}

func (r *Renderer) isChildTopLevel() bool {
	_, ok := r.Output.(childDiscardWriter)
	return ok
}

func templateGlobals(template *Template) *Context {
	if template != nil && template.environment != nil && template.environment.Context != nil {
		return template.environment.Context
	}
	return EmptyContext()
}

func isolateRenderEnvironment(environment *Environment, template *Template) *Environment {
	if environment == nil {
		return nil
	}
	if environment.Context == nil {
		env := *environment
		env.Context = EmptyContext()
		return &env
	}
	if template != nil && template.environment != nil && environment.Context == template.environment.Context {
		env := *environment
		env.Context = environment.Context.Inherit()
		return &env
	}
	return environment
}

// NewRenderer initializes a new renderer
func NewRenderer(environment *Environment, wr io.Writer, config *config.Config, loader loaders.Loader, template *Template) *Renderer {
	// A direct caller can pass the template's globals as the render context.
	// Keep template assignments (including self) in a separate frame.
	environment = isolateRenderEnvironment(environment, template)
	r := newRenderer(environment, wr, config, loader, template)
	r.render = &renderState{
		globals: templateGlobals(template),
		imports: make(map[string]bool),
	}
	return r
}

func newRenderer(environment *Environment, wr io.Writer, config *config.Config, loader loaders.Loader, template *Template) *Renderer {
	if _, ok := wr.(childDiscardWriter); ok {
		wr = io.Discard
	}
	r := &Renderer{
		Config:      config.Inherit(),
		Environment: environment,
		Template:    template,
		RootNode:    template.root,
		Output:      wr,
		Loader:      loader,
	}
	r.Environment.Context.Set("self", Self(r))
	return r
}

func (r *Renderer) renderState() *renderState {
	if r.render != nil {
		return r.render
	}
	if r.Environment != nil {
		r.Environment = isolateRenderEnvironment(r.Environment, r.Template)
	}
	r.render = &renderState{
		globals: templateGlobals(r.Template),
		imports: make(map[string]bool),
	}
	return r.render
}

// Inherit creates a new sub renderer
func (r *Renderer) Inherit() *Renderer {
	sub := *r
	env := *r.Environment
	env.Context = env.Context.Inherit()
	sub.Environment = &env
	sub.Config = r.Config.Inherit()
	sub.exports = nil // Nested scopes cannot define module exports.
	return &sub
}

// Include runs an included template in the current render, preserving the
// globals and the active import chain across the include.
func (r *Renderer) Include(t *Template) error {
	state := r.renderState()
	if r.exports != nil {
		// Included definitions must not overwrite the module's exports.
		r = r.Inherit()
	}
	self, hasSelf := r.Environment.Context.Get("self")
	if hasSelf {
		defer r.Environment.Context.Set("self", self)
	}
	sub := newRenderer(r.Environment, r.Output, r.Config, t.loader, t)
	sub.render = state
	return sub.Execute()
}

// Bind assigns a template name. Top-level set and macro definitions are
// exported, while an import using the same name makes it local again.
func (r *Renderer) Bind(name string, value any, export bool) {
	r.Environment.Context.Set(name, value)
	if r.exports != nil && !strings.HasPrefix(name, "_") {
		r.exports[name] = export
	}
}

// Import executes a template in its own scope and returns its public definitions.
func (r *Renderer) Import(expr nodes.Expression, withContext bool) (map[string]any, error) {
	state := r.renderState()
	name := r.Eval(expr)
	if name.IsError() {
		return nil, errors.Wrap(name, "unable to evaluate import filename")
	}
	if name.IsUndefined() {
		return nil, name.undefinedError()
	}
	path := name.String()
	if path == "" {
		return nil, errors.New("empty import filename")
	}
	filename, err := r.Loader.Resolve(path)
	if err != nil {
		return nil, errors.Wrap(err, "failed to resolve filename")
	}
	if state.imports[filename] {
		return nil, errors.Errorf("circular import of '%s'", filename)
	}
	state.imports[filename] = true
	defer delete(state.imports, filename)

	loader, err := r.Loader.Inherit(filename)
	if err != nil {
		return nil, errors.Wrapf(err, "failed to inherit loader from '%s'", filename)
	}
	base := state.globals
	if withContext {
		base = importSnapshot(r.Environment.Context)
	}
	env := *r.Environment
	env.Context = base.Inherit()
	t, err := NewTemplate(filename, r.Config, loader, &env)
	if err != nil {
		return nil, errors.Wrapf(err, "unable to load template '%s'", filename)
	}
	module := newRenderer(&env, io.Discard, r.Config, loader, t)
	module.render = state
	module.exports = make(map[string]bool)
	if err := module.Execute(); err != nil {
		return nil, errors.Wrapf(err, "unable to execute imported template '%s'", filename)
	}
	exports := make(map[string]any)
	for key, exported := range module.exports {
		if exported {
			exports[key], _ = env.Context.Get(key)
		}
	}
	return exports, nil
}

// importSnapshot copies visible bindings, preserving shadowing and sharing the
// values themselves (for example mutable namespaces).
func importSnapshot(ctx *Context) *Context {
	snapshot := EmptyContext()
	for frame := ctx; frame != nil; frame = frame.parent {
		frame.lock.Lock()
		for name, value := range frame.data {
			if _, seen := snapshot.data[name]; seen || isImportHidden(name, value) {
				continue
			}
			snapshot.data[name] = value
		}
		frame.lock.Unlock()
	}
	return snapshot
}

// isImportHidden identifies block and call helpers that belong only to the
// calling scope and should not shadow or leak into an imported module.
func isImportHidden(name string, value any) bool {
	switch name {
	case "self":
		return true
	case "super":
		if v, ok := value.(*Value); ok && v != nil {
			value = v.Interface()
		}
		_, ok := value.(func() string)
		return ok
	case "caller":
		if v, ok := value.(*Value); ok && v != nil {
			value = v.Interface()
		}
		_, ok := value.(callerBlock)
		return ok
	default:
		return false
	}
}

// Visit implements the nodes.Visitor interface
func (r *Renderer) Visit(node nodes.Node) (nodes.Visitor, error) {
	switch n := node.(type) {
	case *nodes.Comment:
		return nil, nil
	case *nodes.Data:
		if r.isChildTopLevel() {
			return nil, nil
		}
		output := n.Data.Val
		if n.RemoveFirstLineReturn {
			output = strings.TrimPrefix(output, "\r\n")
			output = strings.TrimPrefix(output, "\n")
		}
		if n.Trim.Left {
			output = strings.TrimLeft(output, " \r\n\t")
		}
		if n.Trim.Right {
			output = strings.TrimRight(output, " \r\n\t")
		}
		if n.RemoveTrailingWhiteSpaceFromLastLine {
			lines := strings.Split(output, "\n")
			lines = append(lines[0:len(lines)-1], strings.TrimRight(lines[len(lines)-1], " \n\t\r"))
			output = strings.Join(lines, "\n")
		}
		_, err := io.WriteString(r.Output, output)
		return nil, err
	case *nodes.Output:
		if r.isChildTopLevel() {
			return nil, nil
		}
		var value *Value
		if n.Condition != nil {
			condition := r.Eval(n.Condition)
			if condition.IsError() {
				return nil, NewRuntimeError(
					errors.Wrapf(condition, `Unable to render condition at line %d: %s`, n.Condition.Position().Line, n.Condition),
					n.Condition,
				)
			}
			if condition.IsStrictUndefined() {
				return nil, NewRuntimeError(
					errors.Errorf(`Unable to render condition at line %d: %s`, n.Condition.Position().Line, condition.String()),
					n.Condition,
				)
			}

			if !condition.IsNil() && condition.IsTrue() {
				value = r.Eval(n.Expression)
			} else if condition.IsNil() || !condition.IsTrue() {
				if n.Alternative != nil {
					value = r.Eval(n.Alternative)
				} else {
					return nil, nil
				}
			} else {
				return nil, NewRuntimeError(
					errors.Wrapf(condition, `Unable to evaluation condition as boolean at line %d: %s`, n.Condition.Position().Line, n.Condition),
					n.Condition,
				)
			}
		} else {
			value = r.Eval(n.Expression)
		}
		if value.IsError() {
			return nil, NewRuntimeError(
				errors.Wrapf(value, `Unable to render expression at line %d: %s`, n.Expression.Position().Line, n.Expression),
				n.Expression,
			)
		}
		if value.IsStrictUndefined() {
			return nil, NewRuntimeError(
				errors.Errorf(`Unable to render expression at line %d: value is undefined`, n.Expression.Position().Line),
				n.Expression,
			)
		}
		var err error
		if r.Config.AutoEscape && !value.Safe {
			_, err = io.WriteString(r.Output, value.Escaped())
		} else {
			_, err = io.WriteString(r.Output, value.String())
		}
		return nil, err
	case *nodes.ControlStructureBlock:
		if r.isChildTopLevel() && (n.Name == "extends" || n.Name == "block") {
			return nil, nil
		}
		controlStructure, ok := n.ControlStructure.(ControlStructure)
		if ok {
			if err := controlStructure.Execute(r, n); err != nil {
				return nil, NewRuntimeError(err, n.ControlStructure)
			}
		}
		return nil, nil
	default:
		return r, nil
	}
}

// ExecuteWrapper wraps the nodes.Wrapper execution logic
func (r *Renderer) ExecuteWrapper(wrapper *nodes.Wrapper) error {
	return nodes.Walk(r.Inherit(), wrapper)
}

// ExecuteIfWrapper wraps the nodes.Wrapper execution logic and updates the parent context
func (r *Renderer) ExecuteIfWrapper(wrapper *nodes.Wrapper) error {
	// A top-level conditional belongs to the module scope. Macros declared
	// inside it must see later assignments in that same scope.
	if r.exports != nil {
		return nodes.Walk(r, wrapper)
	}
	sub := r.Inherit()
	if err := nodes.Walk(sub, wrapper); err != nil {
		return err
	}
	r.Environment.Context.Update(sub.Environment.Context)
	return nil
}

func (r *Renderer) Execute() error {
	r.renderState()
	// Execute top-level statements of child templates in inheritance order
	// (child -> parent -> ... -> root) before rendering the root template,
	// matching Jinja2 semantics so top-level imports, macros, and assignments
	// in child templates are visible inside blocks and ancestor templates.
	root := r.RootNode
	loader := r.Loader
	for root.Parent != nil {
		child := *r
		child.Loader = loader
		child.Output = childDiscardWriter{}
		if err := nodes.Walk(&child, root); err != nil {
			return err
		}
		root = root.Parent
		if root.Parent != nil && loader != nil {
			if inherited, err := loader.Inherit(root.Identifier); err == nil {
				loader = inherited
			}
		}
	}

	return nodes.Walk(r, root)
}

func (r *Renderer) Evaluator() *Evaluator {
	loader := r.Loader
	if loader == nil && r.Template != nil && r.Template.parser != nil {
		loader = r.Template.parser.Loader
	}
	return &Evaluator{
		Environment: r.Environment,
		Config:      r.Config,
		Loader:      loader,
	}
}

func (r *Renderer) Eval(node nodes.Expression) *Value {
	e := r.Evaluator()
	return e.Eval(node)
}
