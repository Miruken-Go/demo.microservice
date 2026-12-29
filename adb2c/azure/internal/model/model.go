package model

import (
	"time"

	"github.com/miruken-go/demo.microservice/adb2c/api"
)

type (
	Scope struct {
		Name         string   `json:"name"`
		PrincipalIDs []string `json:"principalIds"`
	}

	Subject struct {
		ID        string    `json:"id"`
		Scopes    []Scope   `json:"scopes"`
		CreatedAt time.Time `json:"createdAt"`
	}
	SubjectMap map[string]any

	Principal struct {
		ID          string   `json:"id"`
		Type        string   `json:"type"`
		Name        string   `json:"name"`
		Scope       string   `json:"scope"`
		Description string   `json:"description"`
		IncludedIDs []string `json:"includedIds"`
	}
)

// Subject

func (m *Subject) ToAPI() api.Subject {
	scopes := m.Scopes
	scopedPs := make([]api.ScopedPrincipals, len(scopes))
	for i, scope := range scopes {
		principals := make([]api.Principal, len(scope.PrincipalIDs))
		for j, pid := range scope.PrincipalIDs {
			principals[j] = api.Principal{ID: pid}
		}
		scopedPs[i] = api.ScopedPrincipals{Scope: scope.Name, Principals: principals}
	}
	return api.Subject{
		ID:     m.ID,
		Scopes: scopedPs,
	}
}

func (m SubjectMap) ToAPI() api.Subject {
	var scopedPs []api.ScopedPrincipals
	if val, ok := m["scopes"]; ok && val != nil {
		scopes := val.([]any)
		scopedPs = make([]api.ScopedPrincipals, len(scopes))
		for i, scope := range scopes {
			scopeMap := scope.(map[string]any)
			scopeName := scopeMap["name"].(string)
			principalIDs := scopeMap["principalIds"].([]any)
			ps := make([]api.Principal, len(principalIDs))
			for j, pid := range principalIDs {
				ps[j] = api.Principal{ID: pid.(string)}
			}
			scopedPs[i] = api.ScopedPrincipals{Scope: scopeName, Principals: ps}
		}
	}

	return api.Subject{
		ID:     m["id"].(string),
		Scopes: scopedPs,
	}
}

// Principal

func (m *Principal) ToAPI() api.Principal {
	ids := m.IncludedIDs
	included := make([]api.Principal, len(ids))
	for i, id := range ids {
		included[i] = api.Principal{ID: id}
	}
	return api.Principal{
		ID:          m.ID,
		Type:        m.Type,
		Name:        m.Name,
		Description: m.Description,
		Includes:    included,
	}
}
