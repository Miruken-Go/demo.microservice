package graph

import (
	"maps"
	"sync"
	"sync/atomic"

	a "github.com/microsoftgraph/msgraph-sdk-go-core/authentication"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/golang-jwt/jwt/v5"
	msgraphsdkgo "github.com/microsoftgraph/msgraph-sdk-go"
	"github.com/miruken-go/miruken/v2/config"
	"github.com/miruken-go/miruken/v2/provides"
	"github.com/miruken-go/miruken/v2/security"
)

type (
	// Factory of GraphServiceClient.
	Factory struct {
		cfg     Config
		clients atomic.Pointer[map[string]any]
		lock    sync.Mutex
	}

	// Client is a typed wrapper for a GraphServiceClient.
	Client[T azcore.TokenCredential] struct {
		*msgraphsdkgo.GraphServiceClient
		cred T
	}
)

// Client

func (c *Client[T]) Credential() azcore.TokenCredential {
	return c.cred
}

// Factory

func (f *Factory) Constructor(
	_ *struct {
		config.Load `path:"Graph"`
	}, cfg Config,
) {
	f.cfg = cfg
}

func (f *Factory) ClientSecret(
	_ *provides.It,
	subject security.Subject,
) (*Client[*azidentity.ClientSecretCredential], error) {
	claims, ok := jwtClaims(subject)
	if !ok {
		return nil, nil
	}

	// Require aud (client id) claim
	var clientID string
	if aud, ok := claims["aud"]; !ok {
		return nil, nil
	} else {
		clientID = aud.(string)
	}

	// Use existing client secret credential
	if cache := f.clients.Load(); cache != nil {
		if cred, ok := (*cache)[clientID]; ok {
			if csc, ok := cred.(*Client[*azidentity.ClientSecretCredential]); ok {
				return csc, nil
			}
			return nil, nil
		}
	}

	// Lookup secret for client id
	secret := f.secret(clientID)
	if secret == "" {
		return nil, nil
	}

	// Require tenant id claim
	var tenantID string
	if tid, ok := claims["tid"]; !ok {
		return nil, nil
	} else {
		tenantID = tid.(string)
	}

	f.lock.Lock()
	defer f.lock.Unlock()

	cache := f.clients.Load()
	if cache != nil {
		if cred, ok := (*cache)[clientID]; ok {
			if csc, ok := cred.(*Client[*azidentity.ClientSecretCredential]); ok {
				return csc, nil
			}
			return nil, nil
		}
		cc := maps.Clone(*cache)
		cache = &cc
	} else {
		cache = &map[string]any{}
	}

	// Create client secret credential
	cred, err := azidentity.NewClientSecretCredential(tenantID, clientID, secret, nil)
	if err != nil {
		return nil, err
	}

	// Create request adapter with authentication
	auth, err := a.NewAzureIdentityAuthenticationProviderWithScopes(
		cred, []string{"https://graph.microsoft.com/.default"})
	if err != nil {
		return nil, err
	}

	requestAdapter, err := msgraphsdkgo.NewGraphRequestAdapter(auth)
	if err != nil {
		return nil, err
	}

	client := &Client[*azidentity.ClientSecretCredential]{
		msgraphsdkgo.NewGraphServiceClient(requestAdapter),
		cred,
	}

	(*cache)[clientID] = client
	f.clients.Store(cache)
	return client, nil
}

func (f *Factory) secret(clientID string) string {
	for _, client := range f.cfg.ClientSecret {
		if client.ID == clientID {
			return client.Secret
		}
	}
	return ""
}

// jwtClaims returns the claims of the subject's jwt credential.
func jwtClaims(subject security.Subject) (jwt.MapClaims, bool) {
	var token *jwt.Token
	for _, c := range subject.Credentials() {
		if t, ok := c.(*jwt.Token); ok {
			token = t
		}
	}
	if token == nil {
		return nil, false
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	return claims, ok
}
