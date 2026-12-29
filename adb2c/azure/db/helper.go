package db

import (
	context0 "context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/data/azcosmos"
	"github.com/go-logr/logr"
	"github.com/miruken-go/miruken/v2/promise"
)

//nolint:contextcheck // ctx is optional for callers that have none
func ReadItem[T any](
	ctx context0.Context,
	id string,
	pk azcosmos.PartitionKey,
	container *azcosmos.ContainerClient,
	opts *azcosmos.ItemOptions,
) (azcosmos.ItemResponse, T, bool, error) {
	if container == nil {
		panic("container cannot be nil")
	}
	if ctx == nil {
		ctx = context0.Background()
	}
	var item T
	var resError *azcore.ResponseError
	res, err := container.ReadItem(ctx, pk, id, opts)
	if errors.As(err, &resError) {
		if resError.StatusCode == http.StatusNotFound {
			return res, item, false, nil
		}
	} else if err != nil {
		return res, item, false, err
	}
	err = json.Unmarshal(res.Value, &item)
	return res, item, true, err
}

//nolint:contextcheck // ctx is optional for callers that have none
func CreateItem[T any](
	ctx context0.Context,
	item *T,
	pk azcosmos.PartitionKey,
	container *azcosmos.ContainerClient,
	opts *azcosmos.ItemOptions,
) (azcosmos.ItemResponse, error) {
	if container == nil {
		panic("container cannot be nil")
	}
	bytes, err := json.Marshal(item)
	if err != nil {
		return azcosmos.ItemResponse{}, err
	}
	if ctx == nil {
		ctx = context0.Background()
	}
	return container.CreateItem(ctx, pk, bytes, opts)
}

//nolint:contextcheck // ctx is optional for callers that have none
func ReplaceItem[T any](
	ctx context0.Context,
	op func(*T) (bool, error),
	id string,
	pk azcosmos.PartitionKey,
	container *azcosmos.ContainerClient,
	opts *azcosmos.ItemOptions,
) (azcosmos.ItemResponse, bool, error) {
	if container == nil {
		panic("container cannot be nil")
	}
	if ctx == nil {
		ctx = context0.Background()
	}
	var resError *azcore.ResponseError
	res, err := container.ReadItem(ctx, pk, id, nil)
	if errors.As(err, &resError) {
		if resError.StatusCode == http.StatusNotFound {
			return res, false, nil
		}
	} else if err != nil {
		return res, false, err
	}
	var item T
	err = json.Unmarshal(res.Value, &item)
	if err != nil {
		return res, true, err
	}
	if changed, opErr := op(&item); opErr != nil {
		return res, true, opErr
	} else if !changed {
		return res, true, nil
	}
	bytes, err := json.Marshal(item)
	if err != nil {
		return res, true, err
	}
	if opts != nil {
		if opts.IfMatchEtag == nil {
			opts.IfMatchEtag = &res.ETag
		}
	} else {
		opts = &azcosmos.ItemOptions{
			IfMatchEtag: &res.ETag,
		}
	}
	res, err = container.ReplaceItem(ctx, pk, id, bytes, opts)
	return res, true, err
}

//nolint:contextcheck // ctx is optional for callers that have none
func DeleteItem(
	ctx context0.Context,
	id string,
	pk azcosmos.PartitionKey,
	container *azcosmos.ContainerClient,
	opts *azcosmos.ItemOptions,
) (azcosmos.ItemResponse, bool, error) {
	if container == nil {
		panic("container cannot be nil")
	}
	if ctx == nil {
		ctx = context0.Background()
	}
	var resError *azcore.ResponseError
	res, err := container.DeleteItem(ctx, pk, id, opts)
	if errors.As(err, &resError) {
		if resError.StatusCode == http.StatusNotFound {
			return res, false, nil
		}
	}
	return res, true, err
}

func Container(
	azClient *azcosmos.Client,
	databaseID string,
	containerID string,
) *azcosmos.ContainerClient {
	if azClient == nil {
		panic("azClient cannot be nil")
	}
	database, err := azClient.NewDatabase(databaseID)
	if err != nil {
		panic(fmt.Errorf("error creating %q db client: %w", databaseID, err))
	}
	container, err := database.NewContainer(containerID)
	if err != nil {
		panic(fmt.Errorf("error creating %q container client: %w", containerID, err))
	}
	return container
}

func ProvisionDatabase(
	ctx context0.Context,
	azClient *azcosmos.Client,
	cfg *Config,
	logger logr.Logger,
) *promise.Promise[struct{}] {
	if azClient == nil {
		panic("azClient cannot be nil")
	}
	if cfg == nil {
		panic("cfg cannot be nil")
	}

	return promise.New(ctx, func(
		resolve func(struct{}), reject func(error), _ func(func())) {
		var options *azcosmos.CreateDatabaseOptions
		th := cfg.ThroughputChoice()
		if th != nil {
			options = &azcosmos.CreateDatabaseOptions{
				ThroughputProperties: th,
			}
		}
		// Create database
		var resError *azcore.ResponseError
		_, err := azClient.CreateDatabase(ctx, azcosmos.DatabaseProperties{
			ID: cfg.Name,
		}, options)
		switch {
		case errors.As(err, &resError):
			if resError.StatusCode != http.StatusConflict {
				reject(err)
				return
			}
			logger.Info("database exists", "database", cfg.Name)
		case err != nil:
			reject(err)
			return
		default:
			logger.Info("database created", "database", cfg.Name)
		}
		dbClient, err := azClient.NewDatabase(cfg.Name)
		if err != nil {
			reject(err)
			return
		}

		// Update database
		if th != nil {
			if err := updateThroughput(ctx, dbClient, th); err != nil {
				reject(err)
				return
			}
		}

		// Provision containers
		containers := cfg.Containers
		if len(containers) == 0 {
			resolve(struct{}{})
		}
		promises := make([]*promise.Promise[struct{}], len(containers))
		for i := range containers {
			promises[i] = ProvisionContainer(ctx, dbClient, &containers[i], logger)
		}
		if _, err := promise.All(ctx, promises...).Await(); err != nil {
			reject(err)
			return
		}
		resolve(struct{}{})
	})
}

// updateThroughput replaces the database throughput if it differs from th.
func updateThroughput(
	ctx context0.Context,
	database *azcosmos.DatabaseClient,
	th *azcosmos.ThroughputProperties,
) error {
	res, err := database.ReadThroughput(ctx, nil)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(th, res.ThroughputProperties) {
		_, err = database.ReplaceThroughput(ctx, *th, nil)
	}
	return err
}

func ProvisionContainer(
	ctx context0.Context,
	database *azcosmos.DatabaseClient,
	cfg *ContainerConfig,
	logger logr.Logger,
) *promise.Promise[struct{}] {
	if database == nil {
		panic("database cannot be nil")
	}
	if cfg == nil {
		panic("cfg cannot be nil")
	}

	return promise.New(ctx, func(
		resolve func(struct{}), reject func(error), _ func(func())) {
		var options *azcosmos.CreateContainerOptions
		th := cfg.ThroughputChoice()
		if th != nil {
			options = &azcosmos.CreateContainerOptions{
				ThroughputProperties: th,
			}
		}

		// Create container
		var resError *azcore.ResponseError
		uk := cfg.UniqueKeys
		_, err := database.CreateContainer(ctx, azcosmos.ContainerProperties{
			ID:                     cfg.Name,
			PartitionKeyDefinition: cfg.PartitionKey,
			IndexingPolicy:         cfg.Indexes,
			UniqueKeyPolicy:        uk,
		}, options)
		switch {
		case errors.As(err, &resError):
			if resError.StatusCode != http.StatusConflict {
				reject(err)
				return
			}
			logger.Info("container exists",
				"database", database.ID(), "container", cfg.Name)
		case err != nil:
			reject(err)
			return
		default:
			logger.Info("container created",
				"database", database.ID(), "container", cfg.Name)
			resolve(struct{}{})
			return
		}

		// Update container
		if uk == nil && th == nil {
			resolve(struct{}{})
			return
		}
		if err := updateContainer(ctx, database, cfg, th, logger); err != nil {
			reject(err)
			return
		}
		resolve(struct{}{})
	})
}

// updateContainer brings an existing container up to date with cfg.
func updateContainer(
	ctx context0.Context,
	database *azcosmos.DatabaseClient,
	cfg *ContainerConfig,
	th *azcosmos.ThroughputProperties,
	logger logr.Logger,
) error {
	uk := cfg.UniqueKeys
	container, err := database.NewContainer(cfg.Name)
	if err != nil {
		return err
	}
	res, err := container.Read(ctx, nil)
	if err != nil {
		return err
	}
	if uk != nil {
		cp := res.ContainerProperties
		if !reflect.DeepEqual(uk, cp.UniqueKeyPolicy) {
			cp.UniqueKeyPolicy = uk
			_, err = container.Replace(ctx, *cp, nil)
			if err != nil {
				return err
			}
			logger.Info("container indexes updated",
				"database", database.ID(), "container", cfg.Name)
		}
	}
	if th != nil {
		res, err := container.ReadThroughput(ctx, nil)
		if err == nil {
			tp := res.ThroughputProperties
			if !reflect.DeepEqual(th, tp) {
				_, err = container.ReplaceThroughput(ctx, *th, nil)
			}
		}
		if err != nil {
			return err
		}
		logger.Info("container throughput updated",
			"database", database.ID(), "container", cfg.Name)
	}
	return nil
}
