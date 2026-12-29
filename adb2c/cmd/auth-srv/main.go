package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/data/azcosmos"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/go-logr/logr"
	"github.com/go-logr/zerologr"
	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/env/v2"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
	"github.com/miruken-go/demo.microservice/adb2c/azure"
	"github.com/miruken-go/demo.microservice/adb2c/azure/db"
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
	"github.com/rs/zerolog"
)

type Config struct {
	App struct {
		Version string
		Source  struct {
			URL string
		}
	}
	Server  httpsrv.Config
	OpenAPI openapi.Config
}

func main() {
	// logging
	zl := zerolog.New(os.Stdout)
	zl = zl.With().Timestamp().Logger()
	logger := zerologr.New(&zl)

	// configuration
	var k = koanf.New(".")
	err := k.Load(file.Provider("./app.yml"), yaml.Parser(),
		koanf.WithMergeFunc(koanfp.Merge))
	if err != nil {
		logger.Error(err, "error loading app.yml configuration")
		os.Exit(1)
	}
	err = k.Load(env.Provider("__", env.Opt{}), nil,
		koanf.WithMergeFunc(koanfp.Merge))
	if err != nil {
		logger.Error(err, "error loading env configuration")
		os.Exit(1)
	}

	var appConfig Config
	if err = k.Unmarshal("", &appConfig); err != nil {
		logger.Error(err, "error unmarshalling configuration")
		os.Exit(1)
	}

	// openapi generator
	openapiGen := openapi.Feature(&openapi3.T{
		Info: &openapi3.Info{
			Title:       "Authorization Api",
			Description: "REST Api for managing User Authorization",
			License: &openapi3.License{
				Name: "MIT",
				URL:  "https://opensource.org/licenses/MIT",
			},
			Contact: &openapi3.Contact{
				Name: "Miruken",
				URL:  "https://github.com/Miruken-Go/demo.microservice",
			},
		},
		ExternalDocs: &openapi3.ExternalDocs{
			Description: "adb2c-auth-srv/" + appConfig.App.Version,
			URL:         appConfig.App.Source.URL,
		},
		Components: &openapi3.Components{
			SecuritySchemes: openapi3.SecuritySchemes{
				"adb2c_auth": &openapi3.SecuritySchemeRef{
					Value: &openapi3.SecurityScheme{
						Type: "oauth2",
						Flows: &openapi3.OAuthFlows{
							Implicit: &openapi3.OAuthFlow{
								AuthorizationURL: appConfig.OpenAPI.AuthorizationURL,
								TokenURL:         appConfig.OpenAPI.TokenURL,
								Scopes:           appConfig.OpenAPI.ScopeMap(),
							},
						},
						OpenIdConnectUrl: appConfig.OpenAPI.OpenIDConnectURL,
					},
				},
			},
		},
		Security: openapi3.SecurityRequirements{
			{"adb2c_auth": appConfig.OpenAPI.ScopeNames()},
		},
	})

	// initialize context
	ctx, err := setup.New(
		azure.Feature, jwt.Feature(),
		db.Feature(db.Provision[*azcosmos.Client]),
		config.Feature(koanfp.P(k)), stdjson.Feature(),
		logs.Feature(logger), openapiGen).
		Specs(&api.GoPolymorphism{}).
		Options(stdjson.CamelCase).
		Context()

	if err != nil {
		logger.Error(err, "setup failed")
		os.Exit(1)
	}

	// Polymorphic api endpoints
	poly := httpsrv.API(ctx,
		auth.WithFlowAlias("Login.OAuth").Bearer().Required(),
	)

	// configure routes
	var mux http.ServeMux
	mux.Handle("/process", poly)
	mux.Handle("/process/", poly)
	mux.Handle("/publish", poly)
	mux.Handle("/publish/", poly)

	// OpenAPI document and swagger endpoints
	docs := openapiGen.Docs()
	mux.Handle("/openapi", openapi.Handler(docs, true))
	mux.Handle("/", ui.Handler("", docs, &appConfig.OpenAPI))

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
