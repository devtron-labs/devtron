/*
 * Copyright (c) 2020-2024. Devtron Inc.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package repository

import (
	"fmt"

	"github.com/go-pg/pg"
	"go.uber.org/zap/zapcore"
)

type DockerRegistryIpsConfig struct {
	tableName             struct{}                        `sql:"docker_registry_ips_config" pg:",discard_unknown_columns"`
	Id                    int                             `sql:"id,pk"`
	DockerArtifactStoreId string                          `sql:"docker_artifact_store_id,notnull"`
	CredentialType        DockerRegistryIpsCredentialType `sql:"credential_type,notnull"`
	CredentialValue       string                          `sql:"credential_value"`
	AppliedClusterIdsCsv  string                          `sql:"applied_cluster_ids_csv"` // -1 means all_cluster
	IgnoredClusterIdsCsv  string                          `sql:"ignored_cluster_ids_csv"`
	Active                bool                            `sql:"active,notnull"`
}

// MarshalLogObject decides what zap prints when this model is passed as a log field.
// Only the fields below are printed, so the image-pull credential never reaches the logs.
// A nil *DockerRegistryIpsConfig prints as {}.
// This does not cover the model inside another struct that is logged: zap prints that
// struct's fields in full, so log its IDs instead.
func (config *DockerRegistryIpsConfig) MarshalLogObject(enc zapcore.ObjectEncoder) error {
	if config == nil {
		return nil
	}
	enc.AddInt("id", config.Id)
	enc.AddString("dockerArtifactStoreId", config.DockerArtifactStoreId)
	enc.AddString("credentialType", string(config.CredentialType))
	enc.AddBool("active", config.Active)
	return nil
}

// String prints the same fields, so a plain DockerRegistryIpsConfig value is also
// safe to log or to print with fmt (%v, %+v).
func (config DockerRegistryIpsConfig) String() string {
	enc := zapcore.NewMapObjectEncoder()
	_ = config.MarshalLogObject(enc)
	return fmt.Sprint(enc.Fields)
}

type DockerRegistryIpsCredentialType string

type DockerRegistryIpsConfigRepository interface {
	Save(config *DockerRegistryIpsConfig, tx *pg.Tx) error
	Update(config *DockerRegistryIpsConfig, tx *pg.Tx) error
	FindInActiveByDockerRegistryId(dockerRegistryId string) (*DockerRegistryIpsConfig, error)
	FindByDockerRegistryId(dockerRegistryId string) (*DockerRegistryIpsConfig, error)
}

type DockerRegistryIpsConfigRepositoryImpl struct {
	dbConnection *pg.DB
}

func NewDockerRegistryIpsConfigRepositoryImpl(dbConnection *pg.DB) *DockerRegistryIpsConfigRepositoryImpl {
	return &DockerRegistryIpsConfigRepositoryImpl{dbConnection: dbConnection}
}

func (impl DockerRegistryIpsConfigRepositoryImpl) Save(config *DockerRegistryIpsConfig, tx *pg.Tx) error {
	return tx.Insert(config)
}

func (impl DockerRegistryIpsConfigRepositoryImpl) Update(config *DockerRegistryIpsConfig, tx *pg.Tx) error {
	return tx.Update(config)
}

func (impl DockerRegistryIpsConfigRepositoryImpl) FindByDockerRegistryId(dockerRegistryId string) (*DockerRegistryIpsConfig, error) {
	var dockerRegistryIpsConfig DockerRegistryIpsConfig
	//added limit 1 for fasting querying
	err := impl.dbConnection.Model(&dockerRegistryIpsConfig).
		Where("docker_artifact_store_id = ?", dockerRegistryId).
		Where("active = ?", true).
		Limit(1).Select()
	return &dockerRegistryIpsConfig, err
}

func (impl DockerRegistryIpsConfigRepositoryImpl) FindInActiveByDockerRegistryId(dockerRegistryId string) (*DockerRegistryIpsConfig, error) {
	var dockerRegistryIpsConfig DockerRegistryIpsConfig
	//added limit 1 for fasting querying
	err := impl.dbConnection.Model(&dockerRegistryIpsConfig).
		Where("docker_artifact_store_id = ?", dockerRegistryId).
		Limit(1).Select()
	return &dockerRegistryIpsConfig, err
}
