package principal

//go:generate $GOPATH/bin/miruken -tests

import (
	context0 "context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Azure/azure-sdk-for-go/sdk/data/azcosmos"
	ut "github.com/go-playground/universal-translator"
	"github.com/miruken-go/demo.microservice/adb2c/api"
	"github.com/miruken-go/demo.microservice/adb2c/azure/db"
	"github.com/miruken-go/demo.microservice/adb2c/azure/internal/model"
	"github.com/miruken-go/miruken/v2"
	"github.com/miruken-go/miruken/v2/args"
	"github.com/miruken-go/miruken/v2/handles"
	"github.com/miruken-go/miruken/v2/promise"
	"github.com/miruken-go/miruken/v2/security/authorizes"
	play "github.com/miruken-go/miruken/validates/play/v2"
)

type (
	Handler struct {
		play.Validates1[api.CreatePrincipal]
		play.Validates2[api.IncludePrincipals]
		play.Validates3[api.ExcludePrincipals]
		play.Validates4[api.RemovePrincipal]
		play.Validates5[api.GetPrincipal]
		play.Validates6[api.FindPrincipals]
		play.Validates7[api.ExpandPrincipals]
		play.Validates8[api.ImpliedPrincipals]

		principals *azcosmos.ContainerClient
	}
)

const (
	database  = "adb2c"
	container = "principal"
)

func (h *Handler) Constructor(
	client *azcosmos.Client,
	_ *struct{ args.Optional }, translator ut.Translator,
) {
	h.principals = db.Container(client, database, container)
	h.setValidationRules(translator)
}

func (h *Handler) Create(
	_ *struct {
		handles.It
		authorizes.Required
	}, create api.CreatePrincipal,
	_ *struct{ args.Optional }, ctx context0.Context,
) (p api.PrincipalCreated, err error) {
	id := model.NewID()
	principal := model.Principal{
		ID:    id,
		Type:  create.Type,
		Name:  create.Name,
		Scope: create.Scope,
	}
	if included, ok := model.Union([]string(nil), create.IncludedIDs...); ok {
		principal.IncludedIDs = included
	}
	pk := azcosmos.NewPartitionKeyString(principal.Scope)
	_, err = db.CreateItem(ctx, &principal, pk, h.principals, nil)
	if err == nil {
		p.PrincipalID = id
	}
	return
}

func (h *Handler) Include(
	_ *struct {
		handles.It
		authorizes.Required
	}, assign api.IncludePrincipals,
	_ *struct{ args.Optional }, ctx context0.Context,
) miruken.HandleResult {
	pid := assign.PrincipalID
	pk := azcosmos.NewPartitionKeyString(assign.Scope)
	_, found, err := db.ReplaceItem(ctx, func(principal *model.Principal) (bool, error) {
		updated, changed := model.Union(principal.IncludedIDs, assign.IncludedIDs...)
		if changed {
			principal.IncludedIDs = updated
		}
		return changed, nil
	}, pid, pk, h.principals, nil)
	switch {
	case !found:
		return miruken.NotHandled
	case err != nil:
		return miruken.NotHandled.WithError(err)
	default:
		return miruken.Handled
	}
}

func (h *Handler) Exclude(
	_ *struct {
		handles.It
		authorizes.Required
	}, revoke api.ExcludePrincipals,
	_ *struct{ args.Optional }, ctx context0.Context,
) miruken.HandleResult {
	pid := revoke.PrincipalID
	pk := azcosmos.NewPartitionKeyString(revoke.Scope)
	_, found, err := db.ReplaceItem(ctx, func(principal *model.Principal) (bool, error) {
		updated, changed := model.Difference(principal.IncludedIDs, revoke.ExcludedIDs...)
		if changed {
			if len(updated) == 0 {
				principal.IncludedIDs = nil
			} else {
				principal.IncludedIDs = updated
			}
		}
		return changed, nil
	}, pid, pk, h.principals, nil)
	switch {
	case !found:
		return miruken.NotHandled
	case err != nil:
		return miruken.NotHandled.WithError(err)
	default:
		return miruken.Handled
	}
}

func (h *Handler) Remove(
	_ *struct {
		handles.It
		authorizes.Required
	}, remove api.RemovePrincipal,
	_ *struct{ args.Optional }, ctx context0.Context,
) miruken.HandleResult {
	pid := remove.PrincipalID
	pk := azcosmos.NewPartitionKeyString(remove.Scope)
	_, found, err := db.DeleteItem(ctx, pid, pk, h.principals, nil)
	switch {
	case !found:
		return miruken.NotHandled
	case err != nil:
		return miruken.NotHandled.WithError(err)
	default:
		return miruken.Handled
	}
}

func (h *Handler) Get(
	_ *handles.It, get api.GetPrincipal,
	_ *struct{ args.Optional }, ctx context0.Context,
) (api.Principal, miruken.HandleResult) {
	pid := get.PrincipalID
	pk := azcosmos.NewPartitionKeyString(get.Scope)
	_, item, found, err := db.ReadItem[model.Principal](ctx, pid, pk, h.principals, nil)
	switch {
	case !found:
		return api.Principal{}, miruken.NotHandled
	case err != nil:
		return api.Principal{}, miruken.NotHandled.WithError(err)
	default:
		return item.ToAPI(), miruken.Handled
	}
}

//nolint:contextcheck // ctx is optional for callers that have none
func (h *Handler) Find(
	_ *handles.It, find api.FindPrincipals,
	_ *struct{ args.Optional }, ctx context0.Context,
) ([]api.Principal, error) {
	var sql strings.Builder
	sql.WriteString("SELECT * FROM principal p")

	var params []azcosmos.QueryParameter

	cond := " WHERE"

	if typ := find.Type; typ != "" {
		sql.WriteString(" WHERE CONTAINS(p.type, @type, true)")
		params = append(params, azcosmos.QueryParameter{Name: "@type", Value: typ})
		cond = " AND"
	}

	if name := find.Name; name != "" {
		sql.WriteString(cond)
		sql.WriteString(" CONTAINS(p.name, @name, true)")
		params = append(params, azcosmos.QueryParameter{Name: "@name", Value: name})
	}

	if ctx == nil {
		ctx = context0.Background()
	}

	pk := azcosmos.NewPartitionKeyString(find.Scope)
	queryPager := h.principals.NewQueryItemsPager(sql.String(),
		pk, &azcosmos.QueryOptions{QueryParameters: params})

	principals := make([]api.Principal, 0)
	for queryPager.More() {
		queryResponse, err := queryPager.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, item := range queryResponse.Items {
			var principal model.Principal
			if err := json.Unmarshal(item, &principal); err != nil {
				return nil, err
			}
			principals = append(principals, principal.ToAPI())
		}
	}

	return principals, nil
}

func (h *Handler) Expand(
	_ *handles.It, expand api.ExpandPrincipals,
	_ *struct{ args.Optional }, ctx context0.Context,
) *promise.Promise[[]api.Principal] {
	return promise.New(ctx, func(
		resolve func([]api.Principal), reject func(error), _ func(func())) {
		queue := make(map[string][]string, len(expand.PrincipalIDs))
		for _, pid := range expand.PrincipalIDs {
			if _, ok := queue[pid]; !ok {
				queue[pid] = []string{pid}
			}
		}

		if ctx == nil {
			ctx = context0.Background()
		}

		ids := make([]string, 0, len(queue))
		principals := make(map[string]api.Principal, len(expand.PrincipalIDs))
		pk := azcosmos.NewPartitionKeyString(expand.Scope)

		for len(queue) > 0 {
			for pid := range queue {
				if _, found := principals[pid]; found {
					continue
				}
				ids = append(ids, pid)
			}

			if len(ids) == 0 {
				break
			}

			next := make(map[string][]string)
			queryPager := h.principals.NewQueryItemsPager(
				"SELECT * FROM p WHERE ARRAY_CONTAINS(@ids, p.id)",
				pk, &azcosmos.QueryOptions{QueryParameters: []azcosmos.QueryParameter{
					{Name: "@ids", Value: ids}},
				})

			for queryPager.More() {
				queryResponse, err := queryPager.NextPage(ctx)
				if err != nil {
					reject(err)
					return
				}
				for _, item := range queryResponse.Items {
					var principal model.Principal
					if err := json.Unmarshal(item, &principal); err != nil {
						reject(err)
						return
					}
					path := queue[principal.ID]
					for _, childID := range principal.IncludedIDs {
						if slices.Contains(path, childID) {
							reject(fmt.Errorf("circular reference detected: %s", childID))
							return
						}
						next[childID] = append(path, childID)
					}
					principals[principal.ID] = principal.ToAPI()
				}
			}

			if expand.Squash {
				squash(queue, principals)
			}

			queue = next
			ids = ids[:0]
		}

		resolve(slices.AppendSeq(
			make([]api.Principal, 0, len(principals)), maps.Values(principals)))
	})
}

// squash removes principals having all children with the same type.
// This represents a pure grouping which may not be useful for
// authorization.
func squash(
	paths map[string][]string,
	principals map[string]api.Principal,
) {
	for _, path := range paths {
		cnt := len(path)
		if cnt <= 1 {
			continue
		}
		pid := path[cnt-2]
		parent, ok := principals[pid]
		if !ok {
			continue
		}
		matches := 0
		pt := parent.Type
		for _, child := range parent.Includes {
			if child, ok = principals[child.ID]; ok {
				if child.Type != pt {
					break
				}
				matches++
			}
		}
		// All children are same type so remove parent
		if matches == len(parent.Includes) {
			delete(principals, pid)
		}
	}
}

func (h *Handler) Implied(
	_ *handles.It, implied api.ImpliedPrincipals,
	_ *struct{ args.Optional }, ctx context0.Context,
) *promise.Promise[[]string] {
	return promise.New(ctx, func(
		resolve func([]string), reject func(error), _ func(func())) {
		if ctx == nil {
			ctx = context0.Background()
		}

		queue := implied.PrincipalIDs
		ids := make([]string, 0, len(queue))
		principals := make(map[string]struct{}, len(queue))
		pk := azcosmos.NewPartitionKeyString(implied.Scope)

		for len(queue) > 0 {
			for _, pid := range queue {
				if _, found := principals[pid]; found {
					continue
				}
				principals[pid] = struct{}{}
				ids = append(ids, pid)
			}

			if len(ids) == 0 {
				break
			}

			queryPager := h.principals.NewQueryItemsPager(
				"SELECT * FROM p WHERE ARRAY_LENGTH(SetIntersect(p.includedIds, @ids)) != 0",
				pk, &azcosmos.QueryOptions{QueryParameters: []azcosmos.QueryParameter{
					{Name: "@ids", Value: ids}},
				})

			for queryPager.More() {
				queryResponse, err := queryPager.NextPage(ctx)
				if err != nil {
					reject(err)
					return
				}
				queue := queue[:0]
				for _, item := range queryResponse.Items {
					var principal model.Principal
					if err := json.Unmarshal(item, &principal); err != nil {
						reject(err)
						return
					}
					queue = append(queue, principal.ID)
				}
			}
			ids = ids[:0]
		}

		result := make([]string, 0, len(principals))
		for pid := range principals {
			result = append(result, pid)
		}
		resolve(result)
	})
}

func (h *Handler) setValidationRules(
	translator ut.Translator,
) {
	_ = h.Validates1.WithRules(
		play.Rules{
			play.Type[api.CreatePrincipal](play.Constraints{
				"Type":  "required,alphanum",
				"Name":  "required",
				"Scope": "required",
			}),
		}, nil, translator)

	_ = h.Validates2.WithRules(
		play.Rules{
			play.Type[api.IncludePrincipals](play.Constraints{
				"PrincipalID": "required",
				"Scope":       "required",
				"IncludedIDs": "gt=0,dive,required",
			}),
		}, nil, translator)

	_ = h.Validates3.WithRules(
		play.Rules{
			play.Type[api.ExcludePrincipals](play.Constraints{
				"PrincipalID": "required",
				"Scope":       "required",
				"ExcludedIDs": "gt=0,dive,required",
			}),
		}, nil, translator)

	_ = h.Validates4.WithRules(
		play.Rules{
			play.Type[api.RemovePrincipal](play.Constraints{
				"PrincipalID": "required",
				"Scope":       "required",
			}),
		}, nil, translator)

	_ = h.Validates5.WithRules(
		play.Rules{
			play.Type[api.GetPrincipal](play.Constraints{
				"PrincipalID": "required",
				"Scope":       "required",
			}),
		}, nil, translator)

	_ = h.Validates6.WithRules(
		play.Rules{
			play.Type[api.FindPrincipals](play.Constraints{
				"Type":  "omitempty,alphanum",
				"Scope": "required",
			}),
		}, nil, translator)

	_ = h.Validates7.WithRules(
		play.Rules{
			play.Type[api.ExpandPrincipals](play.Constraints{
				"Scope":        "required",
				"PrincipalIDs": "gt=0,dive,required",
			}),
		}, nil, translator)

	_ = h.Validates8.WithRules(
		play.Rules{
			play.Type[api.ImpliedPrincipals](play.Constraints{
				"Scope":        "required",
				"PrincipalIDs": "gt=0,dive,required",
			}),
		}, nil, translator)
}
