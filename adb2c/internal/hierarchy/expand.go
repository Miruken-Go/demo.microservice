package hierarchy

import (
	"fmt"
	"slices"
)

// Member is a principal and the ids of those it directly includes.
type Member struct {
	ID       string
	Includes []string
}

// Source supplies the principals Expand walks.
type Source interface {
	// Loaded reports whether id is already held.
	Loaded(id string) bool

	// Load returns, and holds, the principals that exist among ids.
	Load(ids []string) ([]Member, error)

	// Expanded is told the path to each id of a level once it is loaded.
	// A path starts at a requested id and ends at that id.
	Expanded(paths map[string][]string)
}

// Expand walks down from ids, a level at a time, through everything they
// include.  It fails if a principal includes one of its own ancestors.
func Expand(ids []string, source Source) error {
	paths := make(map[string][]string, len(ids))
	for _, id := range ids {
		paths[id] = []string{id}
	}

	for len(paths) > 0 {
		var pending []string
		for id := range paths {
			if !source.Loaded(id) {
				pending = append(pending, id)
			}
		}
		if len(pending) == 0 {
			break
		}

		members, err := source.Load(pending)
		if err != nil {
			return err
		}

		next := make(map[string][]string)
		for _, member := range members {
			path := paths[member.ID]
			for _, child := range member.Includes {
				if slices.Contains(path, child) {
					return fmt.Errorf("circular reference detected: %s", child)
				}
				// Clipped, so siblings do not share the same memory.
				next[child] = append(slices.Clip(path), child)
			}
		}

		source.Expanded(paths)
		paths = next
	}
	return nil
}
