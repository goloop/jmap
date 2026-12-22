package jmap

// Comparator is one ordered comparison in a /query or /queryChanges
// method (RFC 8620 section 5.5). Arguments is the original object,
// including type-specific properties such as keyword. Treat it as read-only.
type Comparator struct {
	Property  string
	Ascending bool
	Collation string
	Arguments Object
}

// ParseSort validates the common JMAP sort syntax after result references
// have been resolved. The caller checks available properties, collations
// and type-specific arguments, and supplies a stable tie-breaker. Zero
// selects a limit of 16 comparators. A missing, null or empty list selects
// the server's default order.
func ParseSort(raw any, limit int) ([]Comparator, *Error) {
	if limit == 0 {
		limit = 16
	}
	if raw == nil && limit > 0 {
		return nil, nil
	}
	list, ok := raw.([]any)
	if !ok || limit < 0 {
		return nil, &Error{Type: "invalidArguments"}
	}
	if len(list) > limit {
		return nil, &Error{Type: "unsupportedSort"}
	}
	out := make([]Comparator, 0, len(list))
	for _, item := range list {
		args, _ := item.(Object)
		c := Comparator{Ascending: true, Arguments: args}
		c.Property, _ = args["property"].(string)
		if c.Property == "" {
			return nil, &Error{Type: "invalidArguments"}
		}
		if v, exists := args["isAscending"]; exists {
			c.Ascending, ok = v.(bool)
			if !ok {
				return nil, &Error{Type: "invalidArguments"}
			}
		}
		if v, exists := args["collation"]; exists {
			c.Collation, ok = v.(string)
			if !ok || c.Collation == "" {
				return nil, &Error{Type: "invalidArguments"}
			}
		}
		out = append(out, c)
	}
	return out, nil
}
