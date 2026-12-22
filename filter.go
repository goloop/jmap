package jmap

// Filter is a parsed /query filter (RFC 8620 section 5.5). A condition
// has an empty Operator and a method-specific Value. An operator combines
// Conditions and ignores Value.
type Filter[T any] struct {
	Operator   string
	Conditions []Filter[T]
	Value      T
}

// FilterLimits bounds the work needed to validate a single query. Zero
// selects defaults of 64 nodes and 12 levels, counting the root as one.
type FilterLimits struct {
	MaxNodes int
	MaxDepth int
}

// ParseFilter validates the entire tree, including conditions on branches
// that can never match. Decode must validate each method-specific condition
// and may return a JMAP method error. A missing or null top-level filter
// is passed to decode as an empty condition. Nested nulls are invalid.
//
// Syntax errors return invalidArguments. A filter exceeding the configured
// bounds returns unsupportedFilter before any oversized allocation.
func ParseFilter[T any](raw any, limits FilterLimits, decode func(Object) (T, *Error)) (Filter[T], *Error) {
	if limits.MaxNodes == 0 {
		limits.MaxNodes = 64
	}
	if limits.MaxDepth == 0 {
		limits.MaxDepth = 12
	}
	var zero Filter[T]
	if decode == nil || limits.MaxNodes < 1 || limits.MaxDepth < 1 {
		return zero, &Error{Type: "invalidArguments"}
	}
	if raw == nil {
		raw = Object{}
	}
	remaining := limits.MaxNodes - 1
	var parse func(any, int) (Filter[T], *Error)
	parse = func(raw any, depth int) (Filter[T], *Error) {
		obj, ok := raw.(Object)
		if !ok || obj == nil {
			return zero, &Error{Type: "invalidArguments"}
		}
		op, operator := obj["operator"]
		if !operator {
			value, err := decode(obj)
			if err != nil {
				return zero, err
			}
			return Filter[T]{Value: value}, nil
		}
		name, _ := op.(string)
		children, ok := obj["conditions"].([]any)
		if !ok || children == nil || len(obj) != 2 || (name != "AND" && name != "OR" && name != "NOT") {
			return zero, &Error{Type: "invalidArguments"}
		}
		if len(children) > remaining || len(children) > 0 && depth >= limits.MaxDepth {
			return zero, &Error{Type: "unsupportedFilter", Description: "Filter exceeds server limits"}
		}
		// Reserve all siblings before descending. Work and space remain
		// bounded even for a wide tree nested in its first child.
		remaining -= len(children)
		out := Filter[T]{Operator: name, Conditions: make([]Filter[T], len(children))}
		for i, child := range children {
			next, err := parse(child, depth+1)
			if err != nil {
				return zero, err
			}
			out.Conditions[i] = next
		}
		return out, nil
	}
	return parse(raw, 1)
}

// Match evaluates a parsed filter with short-circuit semantics. For NOT,
// none of the children may match. The caller supplies the condition test
// for the current authorized object.
func (f Filter[T]) Match(test func(T) bool) bool {
	switch f.Operator {
	case "":
		return test != nil && test(f.Value)
	case "AND":
		for _, condition := range f.Conditions {
			if !condition.Match(test) {
				return false
			}
		}
		return true
	case "OR", "NOT":
		for _, condition := range f.Conditions {
			if condition.Match(test) {
				return f.Operator == "OR"
			}
		}
		return f.Operator == "NOT"
	default:
		return false
	}
}
