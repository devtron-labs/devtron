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

	"github.com/devtron-labs/common-lib/securestore"
	"github.com/devtron-labs/devtron/internal/sql/constants"
	"github.com/devtron-labs/devtron/pkg/sql"
	globalUtil "github.com/devtron-labs/devtron/util"
	"github.com/go-pg/pg"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

type GitOpsConfigRepository interface {
	CreateGitOpsConfig(model *GitOpsConfig, tx *pg.Tx) (*GitOpsConfig, error)
	UpdateGitOpsConfig(model *GitOpsConfig, tx *pg.Tx) error
	GetGitOpsConfigById(id int) (*GitOpsConfig, error)
	GetAllGitOpsConfig() ([]*GitOpsConfig, error)
	GetAllGitOpsConfigCount() (int, error)
	GetGitOpsConfigByProvider(provider string) (*GitOpsConfig, error)
	CheckIfGitOpsProviderExist(provider string) (bool, error)
	GetGitOpsConfigActive() (*GitOpsConfig, error)
	GetConnection() *pg.DB
	GetEmailIdFromActiveGitOpsConfig() (string, error)
}

type GitOpsConfigRepositoryImpl struct {
	dbConnection       *pg.DB
	logger             *zap.SugaredLogger
	GlobalEnvVariables *globalUtil.GlobalEnvVariables
}

type GitOpsConfig struct {
	tableName             struct{}                    `sql:"gitops_config" pg:",discard_unknown_columns"`
	Id                    int                         `sql:"id,pk"`
	Provider              string                      `sql:"provider"`
	Username              string                      `sql:"username"`
	Token                 securestore.EncryptedString `sql:"token"`
	GitLabGroupId         string                      `sql:"gitlab_group_id"`
	GitHubOrgId           string                      `sql:"github_org_id"`
	AzureProject          string                      `sql:"azure_project"`
	Host                  string                      `sql:"host"`
	Active                bool                        `sql:"active,notnull"`
	AllowCustomRepository bool                        `sql:"allow_custom_repository,notnull"`
	BitBucketWorkspaceId  string                      `sql:"bitbucket_workspace_id"`
	BitBucketProjectKey   string                      `sql:"bitbucket_project_key"`
	EmailId               string                      `sql:"email_id"`
	EnableTLSVerification bool                        `sql:"enable_tls_verification"`
	TlsCert               string                      `sql:"tls_cert"`
	TlsKey                string                      `sql:"tls_key"`
	CaCert                string                      `sql:"ca_cert"`
	AuthMode              constants.AuthMode          `sql:"auth_mode"`
	sql.AuditLog
}

// MarshalLogObject decides what zap prints when this model is passed as a log field.
// Only the fields below are printed, so the token, TLS data and host URL never reach
// the logs. A nil *GitOpsConfig prints as {}.
// This does not cover the model inside another struct that is logged: zap prints that
// struct's fields in full, so log its IDs instead.
func (model *GitOpsConfig) MarshalLogObject(enc zapcore.ObjectEncoder) error {
	if model == nil {
		return nil
	}
	enc.AddInt("id", model.Id)
	enc.AddString("provider", model.Provider)
	enc.AddBool("active", model.Active)
	enc.AddString("authMode", string(model.AuthMode))
	enc.AddBool("allowCustomRepository", model.AllowCustomRepository)
	enc.AddBool("enableTLSVerification", model.EnableTLSVerification)
	return nil
}

// String prints the same fields, so a plain GitOpsConfig value is also safe to log
// or to print with fmt (%v, %+v).
func (model GitOpsConfig) String() string {
	enc := zapcore.NewMapObjectEncoder()
	_ = model.MarshalLogObject(enc)
	return fmt.Sprint(enc.Fields)
}

func NewGitOpsConfigRepositoryImpl(logger *zap.SugaredLogger, dbConnection *pg.DB, variables *globalUtil.EnvironmentVariables) *GitOpsConfigRepositoryImpl {
	return &GitOpsConfigRepositoryImpl{dbConnection: dbConnection, logger: logger, GlobalEnvVariables: variables.GlobalEnvVariables}
}

func (impl *GitOpsConfigRepositoryImpl) GetConnection() *pg.DB {
	return impl.dbConnection
}

func (impl *GitOpsConfigRepositoryImpl) CreateGitOpsConfig(model *GitOpsConfig, tx *pg.Tx) (*GitOpsConfig, error) {
	var err error
	if impl.GlobalEnvVariables.EnablePasswordEncryption {
		model.Token, err = securestore.EncryptString(model.Token.String())
		if err != nil {
			return model, err
		}
	}
	err = tx.Insert(model)
	if err != nil {
		impl.logger.Error(err)
		return model, err
	}
	return model, nil
}
func (impl *GitOpsConfigRepositoryImpl) UpdateGitOpsConfig(model *GitOpsConfig, tx *pg.Tx) (err error) {
	if impl.GlobalEnvVariables.EnablePasswordEncryption {
		model.Token, err = securestore.EncryptString(model.Token.String())
		if err != nil {
			return err
		}
	}
	err = tx.Update(model)
	if err != nil {
		impl.logger.Error(err)
		return err
	}
	return nil
}
func (impl *GitOpsConfigRepositoryImpl) GetGitOpsConfigById(id int) (*GitOpsConfig, error) {
	var model GitOpsConfig
	err := impl.dbConnection.Model(&model).Where("id = ?", id).Select()
	return &model, err
}
func (impl *GitOpsConfigRepositoryImpl) GetAllGitOpsConfig() ([]*GitOpsConfig, error) {
	var userModel []*GitOpsConfig
	err := impl.dbConnection.Model(&userModel).Order("updated_on desc").Select()
	return userModel, err
}
func (impl *GitOpsConfigRepositoryImpl) GetAllGitOpsConfigCount() (int, error) {
	cnt, err := impl.dbConnection.Model(&GitOpsConfig{}).Count()
	return cnt, err
}
func (impl *GitOpsConfigRepositoryImpl) GetGitOpsConfigByProvider(provider string) (*GitOpsConfig, error) {
	var model GitOpsConfig
	err := impl.dbConnection.Model(&model).Where("provider = ?", provider).Select()
	return &model, err
}

func (impl *GitOpsConfigRepositoryImpl) CheckIfGitOpsProviderExist(provider string) (bool, error) {
	found, err := impl.dbConnection.Model((*GitOpsConfig)(nil)).
		Where("provider = ?", provider).
		Exists()
	return found, err
}

func (impl *GitOpsConfigRepositoryImpl) GetGitOpsConfigActive() (*GitOpsConfig, error) {
	var model GitOpsConfig
	err := impl.dbConnection.Model(&model).Where("active = ?", true).Limit(1).Select()
	return &model, err
}

func (impl *GitOpsConfigRepositoryImpl) GetEmailIdFromActiveGitOpsConfig() (string, error) {
	var emailId string
	err := impl.dbConnection.Model((*GitOpsConfig)(nil)).Column("email_id").
		Where("active = ?", true).Select(&emailId)
	return emailId, err
}
