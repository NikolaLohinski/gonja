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

// Renderer is a node visitor in charge of rendering
type Renderer struct {
	Config      *config.Config
	Environment *Environment
	Loader      loaders.Loader
	Template    *Template
	RootNode    *nodes.Template
	Output      io.Writer
}

func (r *Renderer) isChildTopLevel() bool {
	_, ok := r.Output.(childDiscardWriter)
	return ok
}

// NewRenderer initializes a new renderer
func NewRenderer(environment *Environment, wr io.Writer, config *config.Config, loader loaders.Loader, template *Template) *Renderer {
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

// Inherit creates a new sub renderer
func (r *Renderer) Inherit() *Renderer {
	sub := &Renderer{
		Config: r.Config.Inherit(),
		Environment: &Environment{
			Context:           r.Environment.Context.Inherit(),
			Tests:             r.Environment.Tests,
			Filters:           r.Environment.Filters,
			ControlStructures: r.Environment.ControlStructures,
			Methods:           r.Environment.Methods,
		},
		Template: r.Template,
		RootNode: r.RootNode,
		Output:   r.Output,
		Loader:   r.Loader,
	}
	return sub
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
		if r.Config.AutoEscape && value.IsString() && !value.Safe {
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
	sub := r.Inherit()
	if err := nodes.Walk(sub, wrapper); err != nil {
		return err
	}
	r.Environment.Context.Update(sub.Environment.Context)
	return nil
}

func (r *Renderer) Execute() error {
	// Execute top-level statements of child templates in inheritance order
	// (child -> parent -> ... -> root) before rendering the root template,
	// matching Jinja2 semantics so top-level imports, macros, and assignments
	// in child templates are visible inside blocks and ancestor templates.
	root := r.RootNode
	loader := r.Loader
	for root.Parent != nil {
		child := &Renderer{
			Config:      r.Config,
			Environment: r.Environment,
			Loader:      loader,
			Template:    r.Template,
			RootNode:    r.RootNode,
			Output:      childDiscardWriter{},
		}
		if err := nodes.Walk(child, root); err != nil {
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
