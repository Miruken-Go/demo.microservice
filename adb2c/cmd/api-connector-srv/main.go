package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-logr/logr"
	"github.com/go-logr/zerologr"
	"github.com/knadh/koanf/providers/env/v2"
	"github.com/knadh/koanf/v2"
	"github.com/miruken-go/demo.microservice/adb2c/enrich"
	koanfp "github.com/miruken-go/miruken/config/koanf/v2"
	"github.com/miruken-go/miruken/v2/api/http/httpsrv"
	"github.com/miruken-go/miruken/v2/api/http/httpsrv/auth"
	"github.com/miruken-go/miruken/v2/config"
	"github.com/miruken-go/miruken/v2/logs"
	"github.com/miruken-go/miruken/v2/setup"
	"github.com/rs/zerolog"
)

func main() {
	// logging
	zl := zerolog.New(os.Stdout)
	zl = zl.With().Timestamp().Logger()
	logger := zerologr.New(&zl)

	// configuration
	var k = koanf.New(".")
	err := k.Load(env.Provider("__", env.Opt{}), nil,
		koanf.WithMergeFunc(koanfp.Merge))
	if err != nil {
		logger.Error(err, "error loading configuration")
		os.Exit(1)
	}

	// initialize context
	ctx, err := setup.New(
		enrich.Feature(),
		config.Feature(koanfp.P(k)),
		logs.Feature(logger),
	).Context()

	if err != nil {
		logger.Error(err, "setup failed")
		os.Exit(1)
	}

	var mux http.ServeMux
	mux.Handle("/enrich", httpsrv.Use(ctx,
		httpsrv.H[*enrich.Handler](),
		auth.WithFlowAlias("Login.Adb2c").Basic().Required()))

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
