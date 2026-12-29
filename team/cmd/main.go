package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/pprof"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/go-logr/logr"
	"github.com/go-logr/zerologr"
	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
	"github.com/miruken-go/demo.microservice/team"
	"github.com/miruken-go/miruken/api/http/httpsrv/openapi/v2"
	"github.com/miruken-go/miruken/api/http/httpsrv/openapi/v2/ui"
	koanfp "github.com/miruken-go/miruken/config/koanf/v2"
	"github.com/miruken-go/miruken/security/jwt/v2"
	"github.com/miruken-go/miruken/v2/api"
	"github.com/miruken-go/miruken/v2/api/http/httpsrv"
	"github.com/miruken-go/miruken/v2/api/http/httpsrv/auth"
	"github.com/miruken-go/miruken/v2/api/json/stdjson"
	"github.com/miruken-go/miruken/v2/config"
	"github.com/miruken-go/miruken/v2/logs"
	"github.com/miruken-go/miruken/v2/setup"
	play "github.com/miruken-go/miruken/validates/play/v2"
	"github.com/rs/zerolog"
)

func main() {
	// logging
	zl := zerolog.New(os.Stdout)
	zl = zl.With().Timestamp().Logger()
	logger := zerologr.New(&zl)

	// configuration
	var k = koanf.New(".")
	err := k.Load(file.Provider("./app.yml"), yaml.Parser())
	if err != nil {
		logger.Error(err, "error loading configuration")
		os.Exit(1)
	}

	// openapi generator
	openapiGen := openapi.Feature(&openapi3.T{
		Info: &openapi3.Info{
			Title:       "Team Api",
			Description: "REST Api for managing Teams",
			License: &openapi3.License{
				Name: "MIT",
				URL:  "https://opensource.org/licenses/MIT",
			},
			Contact: &openapi3.Contact{
				Name: "Miruken",
				URL:  "https://github.com/Miruken-Go/demo.microservice",
			},
		},
		Components: &openapi3.Components{
			SecuritySchemes: openapi3.SecuritySchemes{
				"team_auth": &openapi3.SecuritySchemeRef{
					Value: &openapi3.SecurityScheme{
						Type: "oauth2",
						Flows: &openapi3.OAuthFlows{
							Implicit: &openapi3.OAuthFlow{ //nolint:gosec // public OAuth endpoints, not credentials
								AuthorizationURL: "https://majorleaguemirukenauthdev.b2clogin.com/majorleaguemirukenauthdev.onmicrosoft.com/oauth2/v2.0/authorize?p=b2c_1a_signup_signin",
								TokenURL:         "https://majorleaguemirukenauthdev.b2clogin.com/majorleaguemirukenauthdev.onmicrosoft.com/oauth2/v2.0/token?p=b2c_1a_signup_signin",
								Scopes: map[string]string{
									"https://majorleaguemirukenauthdev.onmicrosoft.com/league/Group":       "Groups to which the user belongs.",
									"https://majorleaguemirukenauthdev.onmicrosoft.com/league/Role":        "Roles to which the user belongs.",
									"https://majorleaguemirukenauthdev.onmicrosoft.com/league/Entitlement": "Entitlements the user has.",
								},
							},
						},
						OpenIdConnectUrl: "https://majorleaguemirukenauthdev.b2clogin.com/majorleaguemirukenauthdev.onmicrosoft.com/v2.0/.well-known/openid-configuration?p=B2C_1A_SIGNUP_SIGNIN",
					},
				},
			},
		},
		Security: openapi3.SecurityRequirements{
			{"team_auth": []string{
				"https://majorleaguemirukenauthdev.onmicrosoft.com/league/Group",
				"https://majorleaguemirukenauthdev.onmicrosoft.com/league/Role",
				"https://majorleaguemirukenauthdev.onmicrosoft.com/league/Entitlement",
			}},
		},
	})

	// initialize context
	ctx, err := setup.New(
		team.Feature, jwt.Feature(),
		auth.Feature(), play.Feature(),
		config.Feature(koanfp.P(k)), stdjson.Feature(),
		logs.Feature(logger), openapiGen).
		Specs(&api.GoPolymorphism{}).
		Options(stdjson.CamelCase).
		Context()

	if err != nil {
		logger.Error(err, "setup failed")
		os.Exit(1)
	}

	docs := openapiGen.Docs()

	// polymorphic api endpoints
	h := httpsrv.API(ctx,
		auth.WithFlowAlias("login.oauth").Bearer(),
	)

	// configure routes
	var mux http.ServeMux
	mux.Handle("/process", h)
	mux.Handle("/process/", h)
	mux.Handle("/publish", h)
	mux.Handle("/publish/", h)
	mux.Handle("/openapi", openapi.Handler(docs, true))
	mux.Handle("/", ui.Handler("", docs, &openapi.Config{
		ClientID: "35aacb63-777d-4320-9905-92a106af4558",
	}))

	// register pprof handlers
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)

	// start HTTP server
	err = serve(httpsrv.New(&mux, nil), logger)
	ctx.End(nil)
	if err != nil {
		logger.Error(err, "Unable to start HTTP server")
		os.Exit(1)
	}
}

// serve runs srv until it fails or the process is told to stop.
func serve(srv *http.Server, logger logr.Logger) error {
	// handle SIGINT (CTRL+C) gracefully.
	notify, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	srvErr := make(chan error, 1)
	go func() {
		srvErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-srvErr:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		logger.Info("Stopped serving new HTTP connections")
		return nil
	case <-notify.Done():
		stop()
	}

	shutdownCtx, shutdownRelease := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownRelease()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error(err, "Unable to stop HTTP server")
		_ = srv.Close()
	}
	logger.Info("Graceful shutdown complete")
	return nil
}
