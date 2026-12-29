package person

import (
	"time"

	"github.com/miruken-go/demo.microservice/team-api/commands"
	"github.com/miruken-go/demo.microservice/team-api/data"
	"github.com/miruken-go/demo.microservice/team-api/queries"
	"github.com/miruken-go/miruken/v2/handles"
	play "github.com/miruken-go/miruken/validates/play/v2"
)

//go:generate $GOPATH/bin/miruken -tests

type (
	Handler struct {
		play.Validates1[*commands.CreatePerson]
		play.Validates2[*commands.UpdatePerson]
		nextID int32
	}
)

func (h *Handler) Find(
	_ *handles.It, find queries.FindPeople,
) ([]data.Person, error) {
	return []data.Person{
		{ID: 1, FirstName: "John", LastName: "Smith", BirthDate: time.Now()},
	}, nil
}
