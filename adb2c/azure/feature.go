package azure

import (
	"github.com/miruken-go/demo.microservice/adb2c/api"
	"github.com/miruken-go/demo.microservice/adb2c/azure/db"
	"github.com/miruken-go/demo.microservice/adb2c/azure/graph"
	"github.com/miruken-go/demo.microservice/adb2c/azure/principal"
	"github.com/miruken-go/demo.microservice/adb2c/azure/subject"
	"github.com/miruken-go/demo.microservice/adb2c/azure/user"
	"github.com/miruken-go/miruken/v2/setup"
	play "github.com/miruken-go/miruken/validates/play/v2"
)

var Feature = setup.FeatureSet(
	api.Feature, user.Feature,
	db.Feature(), graph.Feature(),
	subject.Feature, principal.Feature,
	play.Feature(),
)
