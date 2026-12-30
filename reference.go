package openddl

import "fmt"

type index struct {
	globals map[string]*Structure
	parents map[*Structure]*Structure
	locals  map[*Structure]map[string]*Structure
}

type indexMode uint8

const (
	parsedNames indexMode = iota
	validateTree
	resolveTree
)

func (d *Document) index(mode indexMode) (*index, error) {
	i := new(index)
	if mode != parsedNames {
		i.parents = make(map[*Structure]*Structure)
	}
	if err := i.walk(d.Roots, nil, 0, mode); err != nil {
		return nil, err
	}
	return i, nil
}

func (i *index) walk(nodes []*Structure, parent *Structure, depth int, mode indexMode) error {
	if depth > MaxDepth {
		return fmt.Errorf("containment nesting exceeds limit")
	}
	var local map[string]*Structure
	for _, n := range nodes {
		if n == nil {
			return fmt.Errorf("nil structure")
		}
		if mode != parsedNames {
			if _, seen := i.parents[n]; seen {
				return fmt.Errorf("structure occurs more than once in containment tree")
			}
			if len(i.parents) >= MaxStructures {
				return fmt.Errorf("structure count exceeds %d", MaxStructures)
			}
			i.parents[n] = parent
		}
		if n.Name != "" {
			switch n.Name[0] {
			case '$':
				if i.globals == nil {
					i.globals = make(map[string]*Structure)
				}
				if i.globals[n.Name] != nil {
					return fmt.Errorf("duplicate global name %s", n.Name)
				}
				i.globals[n.Name] = n
			case '%':
				if local == nil {
					local = make(map[string]*Structure)
				}
				if local[n.Name] != nil {
					return fmt.Errorf("duplicate local name %s", n.Name)
				}
				local[n.Name] = n
			default:
				return fmt.Errorf("invalid structure name %q", n.Name)
			}
		}
		if err := i.walk(n.Children, n, depth+1, mode); err != nil {
			return err
		}
	}
	if mode == resolveTree && local != nil {
		if i.locals == nil {
			i.locals = make(map[*Structure]map[string]*Structure)
		}
		i.locals[parent] = local
	}
	return nil
}

type Resolver struct{ index *index }

func (d *Document) Resolver() (*Resolver, error) {
	i, err := d.index(resolveTree)
	if err != nil {
		return nil, err
	}
	return &Resolver{index: i}, nil
}

func (r *Resolver) Resolve(from *Structure, ref Reference) (*Structure, error) {
	if len(ref.Parts) == 0 {
		return nil, nil
	}
	i := r.index
	parent, member := i.parents[from]
	if from != nil && !member {
		return nil, fmt.Errorf("reference source is not in document")
	}
	first := ref.Parts[0]
	if len(first) < 2 {
		return nil, fmt.Errorf("invalid reference")
	}
	var target *Structure
	switch first[0] {
	case '$':
		target = i.globals[first]
	case '%':
		if from == nil {
			return nil, fmt.Errorf("local reference %q requires a source structure", first)
		}
		target = i.locals[parent][first]
	default:
		return nil, fmt.Errorf("invalid reference %q", first)
	}
	for _, part := range ref.Parts[1:] {
		if target == nil || len(part) < 2 || part[0] != '%' {
			return nil, fmt.Errorf("unresolved or invalid reference %v", ref.Parts)
		}
		target = i.locals[target][part]
	}
	if target == nil {
		return nil, fmt.Errorf("unresolved reference %v", ref.Parts)
	}
	return target, nil
}
