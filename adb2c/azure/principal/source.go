package principal

import (
	context0 "context"
	"encoding/json"

	"github.com/Azure/azure-sdk-for-go/sdk/data/azcosmos"
	"github.com/miruken-go/demo.microservice/adb2c/api"
	"github.com/miruken-go/demo.microservice/adb2c/azure/internal/model"
	"github.com/miruken-go/demo.microservice/adb2c/internal/hierarchy"
)

// principalSource supplies hierarchy.Expand from the principal container.
type principalSource struct {
	handler    *Handler
	ctx        context0.Context //nolint:containedctx // lives for one request
	pk         azcosmos.PartitionKey
	squash     bool
	principals map[string]api.Principal
}

func (s *principalSource) Loaded(id string) bool {
	_, found := s.principals[id]
	return found
}

func (s *principalSource) Load(ids []string) ([]hierarchy.Member, error) {
	queryPager := s.handler.principals.NewQueryItemsPager(
		"SELECT * FROM p WHERE ARRAY_CONTAINS(@ids, p.id)",
		s.pk, &azcosmos.QueryOptions{QueryParameters: []azcosmos.QueryParameter{
			{Name: "@ids", Value: ids}},
		})

	var members []hierarchy.Member
	for queryPager.More() {
		queryResponse, err := queryPager.NextPage(s.ctx)
		if err != nil {
			return nil, err
		}
		for _, item := range queryResponse.Items {
			var principal model.Principal
			if err := json.Unmarshal(item, &principal); err != nil {
				return nil, err
			}
			s.principals[principal.ID] = principal.ToAPI()
			members = append(members, hierarchy.Member{
				ID:       principal.ID,
				Includes: principal.IncludedIDs,
			})
		}
	}
	return members, nil
}

func (s *principalSource) Expanded(paths map[string][]string) {
	if s.squash {
		squash(paths, s.principals)
	}
}
