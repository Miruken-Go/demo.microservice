// Package hierarchy walks principals and the principals that include them.
package hierarchy

// ParentsOf returns the ids of the principals that directly include any of ids.
type ParentsOf func(ids []string) ([]string, error)

// Implied returns ids and the ids of every principal that includes one of
// them, directly or indirectly.
func Implied(ids []string, parentsOf ParentsOf) ([]string, error) {
	seen := make(map[string]struct{}, len(ids))
	result := make([]string, 0, len(ids))
	// visit returns the ids not seen before, adding them to the result.
	visit := func(ids []string) []string {
		var added []string
		for _, id := range ids {
			if _, found := seen[id]; !found {
				seen[id] = struct{}{}
				added = append(added, id)
			}
		}
		result = append(result, added...)
		return added
	}
	for next := visit(ids); len(next) > 0; {
		parents, err := parentsOf(next)
		if err != nil {
			return nil, err
		}
		next = visit(parents)
	}
	return result, nil
}
