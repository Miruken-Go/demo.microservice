package test

import (
	"testing"

	"github.com/miruken-go/demo.microservice/adb2c/api"
	"github.com/miruken-go/miruken/v2/creates"
	"github.com/miruken-go/miruken/v2/setup"
	"github.com/stretchr/testify/assert"
)

func TestFactory(t *testing.T) {
	handler, err := setup.New().Specs(&api.Factory{}).Context()
	assert.NoError(t, err)

	t.Run("RemoveSubject", func(t *testing.T) {
		v, pv, err := creates.Key[any](handler, "api.RemoveSubject")
		assert.NoError(t, err)
		assert.Nil(t, pv)
		assert.IsType(t, &api.RemoveSubject{}, v)
	})
}
