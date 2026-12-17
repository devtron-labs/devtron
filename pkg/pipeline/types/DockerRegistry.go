/*
 * Copyright (c) 2024. Devtron Inc.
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

package types

import (
	"fmt"

	"github.com/devtron-labs/devtron/internal/sql/repository/dockerRegistry"
	"go.uber.org/zap/zapcore"
)

type DockerArtifactStoreBean struct {
	Id                      string                       `json:"id" validate:"required"`
	PluginId                string                       `json:"pluginId,omitempty" validate:"required"`
	RegistryURL             string                       `json:"registryUrl" validate:"required"`
	RegistryType            repository.RegistryType      `json:"registryType" validate:"required"`
	IsOCICompliantRegistry  bool                         `json:"isOCICompliantRegistry"`
	OCIRegistryConfig       map[string]string            `json:"ociRegistryConfig,omitempty"`
	IsPublic                bool                         `json:"isPublic"`
	RepositoryList          []string                     `json:"repositoryList,omitempty"`
	AWSAccessKeyId          string                       `json:"awsAccessKeyId,omitempty"`
	AWSSecretAccessKey      string                       `json:"awsSecretAccessKey,omitempty"`
	AWSRegion               string                       `json:"awsRegion,omitempty"`
	Username                string                       `json:"username,omitempty"`
	Password                string                       `json:"password,omitempty"`
	IsDefault               bool                         `json:"isDefault"`
	Connection              string                       `json:"connection"`
	Cert                    string                       `json:"cert"`
	Active                  bool                         `json:"active"`
	DisabledFields          []DisabledFields             `json:"disabledFields"`
	User                    int32                        `json:"-"`
	DockerRegistryIpsConfig *DockerRegistryIpsConfigBean `json:"ipsConfig,omitempty"`
}

type DockerRegistryIpsConfigBean struct {
	Id                   int                                        `json:"id"`
	CredentialType       repository.DockerRegistryIpsCredentialType `json:"credentialType,omitempty" validate:"oneof=SAME_AS_REGISTRY NAME CUSTOM_CREDENTIAL"`
	CredentialValue      string                                     `json:"credentialValue,omitempty"`
	AppliedClusterIdsCsv string                                     `json:"appliedClusterIdsCsv,omitempty"`
	IgnoredClusterIdsCsv string                                     `json:"ignoredClusterIdsCsv,omitempty"`
	Active               bool                                       `json:"active,omitempty"`
}

// MarshalLogObject decides what zap prints when this registry is passed as a log field.
// Only the fields below are printed, so the password, AWS keys, certificate and
// registry URL (which can contain a password) never reach the logs.
// A nil *DockerArtifactStoreBean prints as {}.
// This does not cover the registry inside another struct that is logged: zap prints that
// struct's fields in full, so log its IDs instead.
func (bean *DockerArtifactStoreBean) MarshalLogObject(enc zapcore.ObjectEncoder) error {
	if bean == nil {
		return nil
	}
	enc.AddString("id", bean.Id)
	enc.AddString("registryType", string(bean.RegistryType))
	enc.AddBool("isOCICompliantRegistry", bean.IsOCICompliantRegistry)
	enc.AddBool("isPublic", bean.IsPublic)
	enc.AddBool("isDefault", bean.IsDefault)
	enc.AddBool("active", bean.Active)
	return nil
}

// String prints the same fields, so a plain DockerArtifactStoreBean value is also safe
// to log or to print with fmt (%v, %+v).
func (bean DockerArtifactStoreBean) String() string {
	enc := zapcore.NewMapObjectEncoder()
	_ = bean.MarshalLogObject(enc)
	return fmt.Sprint(enc.Fields)
}

// MarshalLogObject decides what zap prints when this config is passed as a log field.
// Only the fields below are printed, so the image-pull credential never reaches the logs.
// A nil *DockerRegistryIpsConfigBean prints as {}.
// This does not cover the config inside another struct that is logged: zap prints that
// struct's fields in full, so log its IDs instead.
func (bean *DockerRegistryIpsConfigBean) MarshalLogObject(enc zapcore.ObjectEncoder) error {
	if bean == nil {
		return nil
	}
	enc.AddInt("id", bean.Id)
	enc.AddString("credentialType", string(bean.CredentialType))
	enc.AddBool("active", bean.Active)
	return nil
}

// String prints the same fields, so a plain DockerRegistryIpsConfigBean value is also
// safe to log or to print with fmt (%v, %+v).
func (bean DockerRegistryIpsConfigBean) String() string {
	enc := zapcore.NewMapObjectEncoder()
	_ = bean.MarshalLogObject(enc)
	return fmt.Sprint(enc.Fields)
}

type DisabledFields string
