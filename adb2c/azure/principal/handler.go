package principal

//go:generate $GOPATH/bin/miruken -tests

import (
	context0 "context"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/Azure/azure-sdk-for-go/sdk/data/azcosmos"
	ut "github.com/go-playground/universal-translator"
	"github.com/miruken-go/demo.microservice/adb2c/api"
	"github.com/miruken-go/demo.microservice/adb2c/azure/db"
	"github.com/miruken-go/demo.microservice/adb2c/azure/internal/model"
	"github.com/miruken-go/demo.microservice/adb2c/internal/hierarchy"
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
		if ctx == nil {
			ctx = context0.Background()
		}

		source := &principalSource{
			handler:    h,
			ctx:        ctx,
			pk:         azcosmos.NewPartitionKeyString(expand.Scope),
			squash:     expand.Squash,
			principals: make(map[string]api.Principal, len(expand.PrincipalIDs)),
		}
		if err := hierarchy.Expand(expand.PrincipalIDs, source); err != nil {
			reject(err)
			return
		}

		resolve(slices.AppendSeq(
			make([]api.Principal, 0, len(source.principals)),
			maps.Values(source.principals)))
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

		pk := azcosmos.NewPartitionKeyString(implied.Scope)
		result, err := hierarchy.Implied(implied.PrincipalIDs,
			func(ids []string) ([]string, error) {
				return h.parentsOf(ctx, pk, ids)
			})
		if err != nil {
			reject(err)
			return
		}
		resolve(result)
	})
}

// parentsOf returns the ids of the principals that directly include any of ids.
func (h *Handler) parentsOf(
	ctx context0.Context,
	pk azcosmos.PartitionKey,
	ids []string,
) ([]string, error) {
	queryPager := h.principals.NewQueryItemsPager(
		"SELECT * FROM p WHERE ARRAY_LENGTH(SetIntersect(p.includedIds, @ids)) != 0",
		pk, &azcosmos.QueryOptions{QueryParameters: []azcosmos.QueryParameter{
			{Name: "@ids", Value: ids}},
		})

	var parents []string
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
			parents = append(parents, principal.ID)
		}
	}
	return parents, nil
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
