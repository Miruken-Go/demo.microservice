package test

import (
	"errors"
	"maps"
	"slices"
	"testing"

	"github.com/miruken-go/demo.microservice/adb2c/internal/hierarchy"
	"github.com/stretchr/testify/assert"
)

// source serves a graph of the principals each one directly includes.
type source struct {
	graph  map[string][]string
	loaded map[string]bool
	paths  map[string][]string
	err    error
}

func (s *source) Loaded(id string) bool { return s.loaded[id] }

func (s *source) Load(ids []string) ([]hierarchy.Member, error) {
	if s.err != nil {
		return nil, s.err
	}
	// Order matters to the paths, so keep it fixed.
	ids = slices.Sorted(slices.Values(ids))
	members := make([]hierarchy.Member, len(ids))
	for i, id := range ids {
		s.loaded[id] = true
		members[i] = hierarchy.Member{ID: id, Includes: s.graph[id]}
	}
	return members, nil
}

func (s *source) Expanded(paths map[string][]string) {
	for id, path := range paths {
		s.paths[id] = slices.Clone(path)
	}
}

func newSource(graph map[string][]string) *source {
	return &source{
		graph:  graph,
		loaded: map[string]bool{},
		paths:  map[string][]string{},
	}
}

func TestExpand(t *testing.T) {
	t.Run("loads everything included", func(t *testing.T) {
		s := newSource(map[string][]string{"a": {"b", "c"}, "b": {"d"}, "c": {"d"}})
		assert.NoError(t, hierarchy.Expand([]string{"a", "a"}, s))
		assert.ElementsMatch(t,
			[]string{"a", "b", "c", "d"}, slices.Collect(maps.Keys(s.loaded)))
	})

	t.Run("each deep branch keeps its own path", func(t *testing.T) {
		s := newSource(map[string][]string{"a": {"b"}, "b": {"c"}, "c": {"d", "e"}})
		assert.NoError(t, hierarchy.Expand([]string{"a"}, s))
		assert.Equal(t, []string{"a", "b", "c", "d"}, s.paths["d"])
		assert.Equal(t, []string{"a", "b", "c", "e"}, s.paths["e"])
	})

	t.Run("a sibling is not an ancestor", func(t *testing.T) {
		s := newSource(map[string][]string{
			"a": {"b"}, "b": {"c"}, "c": {"d", "e"}, "d": {"e"}})
		assert.NoError(t, hierarchy.Expand([]string{"a"}, s))
	})

	t.Run("a deep self reference is circular", func(t *testing.T) {
		s := newSource(map[string][]string{
			"a": {"b"}, "b": {"c"}, "c": {"d", "e"}, "d": {"d"}})
		assert.ErrorContains(t, hierarchy.Expand([]string{"a"}, s),
			"circular reference detected: d")
	})

	t.Run("cycle", func(t *testing.T) {
		s := newSource(map[string][]string{"a": {"b"}, "b": {"a"}})
		assert.ErrorContains(t, hierarchy.Expand([]string{"a"}, s),
			"circular reference detected: a")
	})

	t.Run("load error", func(t *testing.T) {
		s := newSource(nil)
		s.err = errors.New("load failed")
		assert.ErrorIs(t, hierarchy.Expand([]string{"a"}, s), s.err)
	})
}
