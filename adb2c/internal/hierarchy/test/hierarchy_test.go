package test

import (
	"errors"
	"slices"
	"testing"

	"github.com/miruken-go/demo.microservice/adb2c/internal/hierarchy"
	"github.com/stretchr/testify/assert"
)

// parents maps a principal to the principals that directly include it.
type parents map[string][]string

func (p parents) of(ids []string) ([]string, error) {
	var result []string
	for _, id := range ids {
		result = append(result, p[id]...)
	}
	return result, nil
}

func TestImplied(t *testing.T) {
	for _, test := range []struct {
		name    string
		graph   parents
		ids     []string
		implied []string
	}{
		{"no ids", parents{}, nil, []string{}},
		{"no parents", parents{}, []string{"user"}, []string{"user"}},
		{
			"chain",
			parents{"user": {"team"}, "team": {"league"}},
			[]string{"user"},
			[]string{"league", "team", "user"},
		},
		{
			"more parents than ids",
			parents{"user": {"admin", "coach", "owner"}},
			[]string{"user"},
			[]string{"admin", "coach", "owner", "user"},
		},
		{
			"grandparents of every parent",
			parents{"user": {"admin", "coach"}, "admin": {"staff"}, "coach": {"team"}},
			[]string{"user"},
			[]string{"admin", "coach", "staff", "team", "user"},
		},
		{
			"shared parent and repeated id",
			parents{"a": {"c"}, "b": {"c"}},
			[]string{"a", "b", "a"},
			[]string{"a", "b", "c"},
		},
		{
			"cycle",
			parents{"a": {"b"}, "b": {"a"}},
			[]string{"a"},
			[]string{"a", "b"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			ids := slices.Clone(test.ids)
			result, err := hierarchy.Implied(ids, test.graph.of)
			assert.NoError(t, err)
			assert.NotNil(t, result)
			assert.ElementsMatch(t, test.implied, result)
			assert.Equal(t, test.ids, ids, "the caller's ids changed")
		})
	}

	t.Run("query error", func(t *testing.T) {
		failed := errors.New("query failed")
		_, err := hierarchy.Implied([]string{"user"},
			func([]string) ([]string, error) { return nil, failed })
		assert.ErrorIs(t, err, failed)
	})
}
