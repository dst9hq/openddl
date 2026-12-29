package openddl

import "fmt"

type index struct {
	globals map[string]*Structure
	parents map[*Structure]*Structure
	locals  map[*Structure]map[string]*Structure
	members map[*Structure]bool
}

func (d *Document) index() (*index, error) {
	i := &index{globals: map[string]*Structure{}, parents: map[*Structure]*Structure{}, locals: map[*Structure]map[string]*Structure{}, members: map[*Structure]bool{}}
	var walk func([]*Structure, *Structure, int) error
	walk = func(nodes []*Structure, parent *Structure, depth int) error {
		if depth > MaxDepth {
			return fmt.Errorf("containment nesting exceeds limit")
		}
		local := map[string]*Structure{}
		i.locals[parent] = local
		for _, n := range nodes {
			if n == nil {
				return fmt.Errorf("nil structure")
			}
			if i.members[n] {
				return fmt.Errorf("structure occurs more than once in containment tree")
			}
			if len(i.members) >= MaxStructures {
				return fmt.Errorf("structure count exceeds %d", MaxStructures)
			}
			i.members[n] = true
			i.parents[n] = parent
			if len(n.Name) > 0 {
				switch n.Name[0] {
				case '$':
					if i.globals[n.Name] != nil {
						return fmt.Errorf("duplicate global name %s", n.Name)
					}
					i.globals[n.Name] = n
				case '%':
					if local[n.Name] != nil {
						return fmt.Errorf("duplicate local name %s", n.Name)
					}
					local[n.Name] = n
				default:
					return fmt.Errorf("invalid structure name %q", n.Name)
				}
			}
			if err := walk(n.Children, n, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(d.Roots, nil, 0); err != nil {
		return nil, err
	}
	return i, nil
}

type Resolver struct{ index *index }

func (d *Document) Resolver() (*Resolver, error) {
	i, err := d.index()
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
	if from != nil && !i.members[from] {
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
		target = i.locals[i.parents[from]][first]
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
