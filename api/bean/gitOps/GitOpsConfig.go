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

package gitOps

import (
	"fmt"
	"time"

	"github.com/devtron-labs/devtron/api/bean"
	"github.com/devtron-labs/devtron/internal/sql/constants"
	"go.uber.org/zap/zapcore"
)

type GitOpsConfigDto struct {
	Id                    int             `json:"id,omitempty"`
	Provider              string          `json:"provider" validate:"oneof=GITLAB GITHUB AZURE_DEVOPS BITBUCKET_CLOUD"`
	Username              string          `json:"username"`
	Token                 string          `json:"token"`
	GitLabGroupId         string          `json:"gitLabGroupId"`
	GitHubOrgId           string          `json:"gitHubOrgId"`
	Host                  string          `json:"host"`
	Active                bool            `json:"active"`
	AzureProjectName      string          `json:"azureProjectName"`
	BitBucketWorkspaceId  string          `json:"bitBucketWorkspaceId"`
	BitBucketProjectKey   string          `json:"bitBucketProjectKey"`
	AllowCustomRepository bool            `json:"allowCustomRepository"`
	EnableTLSVerification bool            `json:"enableTLSVerification"`
	TLSConfig             *bean.TLSConfig `json:"tlsConfig"`
	AuthMode              AuthMode        `json:"authMode"`

	IsCADataPresent      bool `json:"isCADataPresent"`
	IsTLSCertDataPresent bool `json:"isTLSCertDataPresent"`
	IsTLSKeyDataPresent  bool `json:"isTLSKeyDataPresent"`

	// TODO refactoring: create different struct for internal fields
	GitRepoName    string `json:"-"`
	TargetRevision string `json:"-"`
	UserEmailId    string `json:"-"`
	Description    string `json:"-"`
	UserId         int32  `json:"-"`
}

// MarshalLogObject decides what zap prints when this DTO is passed as a log field.
// Only the fields below are printed, so the token, TLS data and host URL (which can
// contain a password) never reach the logs. A nil *GitOpsConfigDto prints as {}.
// This does not cover the DTO inside another struct that is logged: zap prints that
// struct's fields in full, so log its IDs instead.
func (dto *GitOpsConfigDto) MarshalLogObject(enc zapcore.ObjectEncoder) error {
	if dto == nil {
		return nil
	}
	enc.AddInt("id", dto.Id)
	enc.AddString("provider", dto.Provider)
	enc.AddBool("active", dto.Active)
	enc.AddString("authMode", string(dto.AuthMode))
	enc.AddBool("allowCustomRepository", dto.AllowCustomRepository)
	enc.AddBool("enableTLSVerification", dto.EnableTLSVerification)
	return nil
}

// String prints the same fields, so a plain GitOpsConfigDto value is also safe to log
// or to print with fmt (%v, %+v).
func (dto GitOpsConfigDto) String() string {
	enc := zapcore.NewMapObjectEncoder()
	_ = dto.MarshalLogObject(enc)
	return fmt.Sprint(enc.Fields)
}

type AuthMode string

const (
	PASSWORD     AuthMode = "PASSWORD"
	ACCESS_TOKEN AuthMode = "ACCESS_TOKEN"
	API_TOKEN    AuthMode = "API_TOKEN"
)

func (auth AuthMode) IsPassword() bool {
	return auth == PASSWORD || auth == "" //empty for backward compatibility
}

func (auth AuthMode) IsAccessToken() bool {
	return auth == ACCESS_TOKEN
}

func (auth AuthMode) IsApiToken() bool {
	return auth == API_TOKEN
}

func (auth AuthMode) ToInternalAuthMode() constants.AuthMode {

	switch auth {
	case PASSWORD:
		return constants.AUTH_MODE_USERNAME_PASSWORD
	case ACCESS_TOKEN:
		return constants.AUTH_MODE_ACCESS_TOKEN
	case API_TOKEN:
		return constants.AUTH_MODE_API_TOKEN
	}
	return ""
}

func (dto GitOpsConfigDto) GetHostUrl() string {
	return dto.Host
}

type GitRepoRequestDto struct {
	Host                 string `json:"host"`
	Provider             string `json:"provider"`
	GitRepoName          string `json:"gitRepoName"`
	Username             string `json:"username"`
	UserEmailId          string `json:"userEmailId"`
	Token                string `json:"token"`
	GitLabGroupId        string `json:"gitLabGroupId"`
	GitHubOrgId          string `json:"gitHubOrgId"`
	AzureProjectName     string `json:"azureProjectName"`
	BitBucketWorkspaceId string `json:"bitBucketWorkspaceId"`
	BitBucketProjectKey  string `json:"bitBucketProjectKey"`
}

type DetailedErrorGitOpsConfigResponse struct {
	SuccessfulStages  []string          `json:"successfulStages"`
	StageErrorMap     map[string]string `json:"stageErrorMap"`
	ValidatedOn       time.Time         `json:"validatedOn"`
	DeleteRepoFailed  bool              `json:"deleteRepoFailed"`
	ValidationSkipped bool              `json:"validationSkipped"`
}

const (
	GIT_REPO_DEFAULT        = "Default"
	GIT_REPO_NOT_CONFIGURED = "NOT_CONFIGURED" // The value of the constant has been used in the migration script for `custom_gitops_repo_url`; Need to add another migration script if the value is updated.
)

func IsGitOpsRepoNotConfigured(gitRepoUrl string) bool {
	return len(gitRepoUrl) == 0 || gitRepoUrl == GIT_REPO_NOT_CONFIGURED
}

func IsGitOpsRepoConfigured(gitRepoUrl string) bool {
	return !IsGitOpsRepoNotConfigured(gitRepoUrl)
}
