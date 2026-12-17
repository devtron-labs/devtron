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

package pipeline

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/devtron-labs/devtron/internal/sql/repository/chartConfig"
	"github.com/devtron-labs/devtron/internal/util"
	chartRepoRepository "github.com/devtron-labs/devtron/pkg/chartRepo/repository"
	"github.com/devtron-labs/devtron/pkg/deployment/manifest/deploymentTemplate/bean"
	"github.com/devtron-labs/devtron/pkg/deployment/manifest/deploymentTemplate/read"
	pipelineBean "github.com/devtron-labs/devtron/pkg/pipeline/bean"
	"github.com/go-pg/pg"
	"github.com/stretchr/testify/assert"
)

const (
	bindTestAppId      = 1
	bindTestEnvId      = 2
	bindTestOtherAppId = 99
	bindTestOtherEnvId = 98

	bindTestOwnAppRowId   = 10 // app level row of bindTestAppId
	bindTestOtherAppRowId = 11 // app level row of bindTestOtherAppId
	bindTestOwnEnvRowId   = 20 // env level row of bindTestAppId/bindTestEnvId
	bindTestOtherEnvRowId = 21 // env level row of bindTestOtherAppId/bindTestOtherEnvId
	bindTestSameAppEnvRow = 22 // env level row of bindTestAppId/bindTestOtherEnvId
)

const bindTestSecretData = `{"secrets":[{"name":"db-secret","type":"environment","data":{"PASSWORD":"c2VjcmV0"}}]}`
const bindTestCMData = `{"maps":[{"name":"app-cm","type":"environment","data":{"LOG_LEVEL":"debug"}}]}`

// bindFakeConfigMapRepository embeds the interface and implements only the methods used by the tested functions
type bindFakeConfigMapRepository struct {
	chartConfig.ConfigMapRepository
	updates int
}

func (f *bindFakeConfigMapRepository) GetByIdAppLevel(id int) (*chartConfig.ConfigMapAppModel, error) {
	switch id {
	case bindTestOwnAppRowId:
		return &chartConfig.ConfigMapAppModel{Id: id, AppId: bindTestAppId, SecretData: bindTestSecretData, ConfigMapData: bindTestCMData}, nil
	case bindTestOtherAppRowId:
		return &chartConfig.ConfigMapAppModel{Id: id, AppId: bindTestOtherAppId, SecretData: bindTestSecretData, ConfigMapData: bindTestCMData}, nil
	}
	return &chartConfig.ConfigMapAppModel{}, pg.ErrNoRows
}

func (f *bindFakeConfigMapRepository) GetByIdEnvLevel(id int) (*chartConfig.ConfigMapEnvModel, error) {
	switch id {
	case bindTestOwnEnvRowId:
		return &chartConfig.ConfigMapEnvModel{Id: id, AppId: bindTestAppId, EnvironmentId: bindTestEnvId, SecretData: bindTestSecretData, ConfigMapData: bindTestCMData}, nil
	case bindTestOtherEnvRowId:
		return &chartConfig.ConfigMapEnvModel{Id: id, AppId: bindTestOtherAppId, EnvironmentId: bindTestOtherEnvId, SecretData: bindTestSecretData, ConfigMapData: bindTestCMData}, nil
	case bindTestSameAppEnvRow:
		return &chartConfig.ConfigMapEnvModel{Id: id, AppId: bindTestAppId, EnvironmentId: bindTestOtherEnvId, SecretData: bindTestSecretData, ConfigMapData: bindTestCMData}, nil
	}
	return &chartConfig.ConfigMapEnvModel{}, pg.ErrNoRows
}

// the caller's app has no app level row, so the id sent in the request is the one that gets used
func (f *bindFakeConfigMapRepository) GetByAppIdAppLevel(appId int) (*chartConfig.ConfigMapAppModel, error) {
	return &chartConfig.ConfigMapAppModel{}, pg.ErrNoRows
}

func (f *bindFakeConfigMapRepository) UpdateAppLevel(model *chartConfig.ConfigMapAppModel) (*chartConfig.ConfigMapAppModel, error) {
	f.updates++
	return model, nil
}

func (f *bindFakeConfigMapRepository) UpdateEnvLevel(model *chartConfig.ConfigMapEnvModel) (*chartConfig.ConfigMapEnvModel, error) {
	f.updates++
	return model, nil
}

func assertNotFound(t *testing.T, err error) {
	t.Helper()
	var apiErr *util.ApiError
	if assert.True(t, errors.As(err, &apiErr), "expected *util.ApiError, got %v", err) {
		assert.Equal(t, http.StatusNotFound, apiErr.HttpStatusCode)
	}
}

func newBindTestConfigMapService(t *testing.T) (*ConfigMapServiceImpl, *bindFakeConfigMapRepository) {
	logger, err := util.NewSugardLogger()
	if err != nil {
		t.Fatal(err)
	}
	repo := &bindFakeConfigMapRepository{}
	return &ConfigMapServiceImpl{logger: logger, configMapRepository: repo}, repo
}

func TestConfigMapServiceRejectsRowsOfOtherApps(t *testing.T) {
	impl, repo := newBindTestConfigMapService(t)
	cmBody := json.RawMessage(`{"LOG_LEVEL":"info"}`)

	rejected := []struct {
		name string
		call func() error
	}{
		{"CMGlobalFetchForEdit with another app's row", func() error {
			_, err := impl.CMGlobalFetchForEdit("app-cm", bindTestOtherAppRowId, bindTestAppId)
			return err
		}},
		{"CSGlobalFetchForEdit with another app's row", func() error {
			_, err := impl.CSGlobalFetchForEdit("db-secret", bindTestOtherAppRowId, bindTestAppId)
			return err
		}},
		{"CSEnvironmentFetchForEdit with another app's row", func() error {
			_, err := impl.CSEnvironmentFetchForEdit("db-secret", bindTestOtherEnvRowId, bindTestAppId, bindTestEnvId)
			return err
		}},
		{"CSEnvironmentFetchForEdit with same app but another env's row", func() error {
			_, err := impl.CSEnvironmentFetchForEdit("db-secret", bindTestSameAppEnvRow, bindTestAppId, bindTestEnvId)
			return err
		}},
		{"CMGlobalAddUpdate with another app's row", func() error {
			_, err := impl.CMGlobalAddUpdate(&pipelineBean.ConfigDataRequest{Id: bindTestOtherAppRowId, AppId: bindTestAppId,
				ConfigData: []*pipelineBean.ConfigData{{Name: "app-cm", Type: "environment", Data: cmBody}}})
			return err
		}},
		{"CMEnvironmentAddUpdate with another app's row", func() error {
			_, err := impl.CMEnvironmentAddUpdate(&pipelineBean.ConfigDataRequest{Id: bindTestOtherEnvRowId, AppId: bindTestAppId, EnvironmentId: bindTestEnvId,
				ConfigData: []*pipelineBean.ConfigData{{Name: "app-cm", Type: "environment", Data: cmBody}}})
			return err
		}},
		{"CMGlobalDelete with another app's row", func() error {
			_, err := impl.CMGlobalDelete("app-cm", bindTestOtherAppRowId, bindTestAppId, 2)
			return err
		}},
		{"CSGlobalDelete with another app's row", func() error {
			_, err := impl.CSGlobalDelete("db-secret", bindTestOtherAppRowId, bindTestAppId, 2)
			return err
		}},
		{"CMEnvironmentDelete with another app's row", func() error {
			_, err := impl.CMEnvironmentDelete("app-cm", bindTestOtherEnvRowId, bindTestAppId, bindTestEnvId, 2)
			return err
		}},
		{"CSEnvironmentDelete with same app but another env's row", func() error {
			_, err := impl.CSEnvironmentDelete("db-secret", bindTestSameAppEnvRow, bindTestAppId, bindTestEnvId, 2)
			return err
		}},
	}
	for _, tt := range rejected {
		t.Run(tt.name, func(t *testing.T) {
			assertNotFound(t, tt.call())
			assert.Zero(t, repo.updates, "row of another app/env must not be updated")
		})
	}

	t.Run("CSGlobalFetchForEdit with own row returns the secret", func(t *testing.T) {
		res, err := impl.CSGlobalFetchForEdit("db-secret", bindTestOwnAppRowId, bindTestAppId)
		assert.NoError(t, err)
		if assert.Len(t, res.ConfigData, 1) {
			assert.Equal(t, "db-secret", res.ConfigData[0].Name)
		}
	})
	t.Run("CMGlobalFetchForEdit with own row returns the config map", func(t *testing.T) {
		res, err := impl.CMGlobalFetchForEdit("app-cm", bindTestOwnAppRowId, bindTestAppId)
		assert.NoError(t, err)
		assert.Len(t, res.ConfigData, 1)
	})
	t.Run("CSEnvironmentFetchForEdit with own row returns the secret", func(t *testing.T) {
		res, err := impl.CSEnvironmentFetchForEdit("db-secret", bindTestOwnEnvRowId, bindTestAppId, bindTestEnvId)
		assert.NoError(t, err)
		assert.Len(t, res.ConfigData, 1)
	})
	t.Run("CSEnvironmentFetchForEdit with id 0 (inherited secret) is not rejected", func(t *testing.T) {
		_, err := impl.CSEnvironmentFetchForEdit("db-secret", 0, bindTestAppId, bindTestEnvId)
		assert.NoError(t, err)
	})
}

type bindFakeEnvConfigOverrideReadService struct {
	read.EnvConfigOverrideService
}

func (f *bindFakeEnvConfigOverrideReadService) GetByIdIncludingInactive(id int) (*bean.EnvConfigOverride, error) {
	return &bean.EnvConfigOverride{Id: id, TargetEnvironment: bindTestOtherEnvId,
		Chart: &chartRepoRepository.Chart{AppId: bindTestOtherAppId}}, nil
}

func TestResetEnvironmentPropertiesRejectsOverrideOfOtherAppEnv(t *testing.T) {
	logger, err := util.NewSugardLogger()
	if err != nil {
		t.Fatal(err)
	}
	// no db dependencies are set, so reaching the reset logic would panic
	impl := &PropertiesConfigServiceImpl{logger: logger, envConfigOverrideReadService: &bindFakeEnvConfigOverrideReadService{}}
	cases := []struct {
		name         string
		appId, envId int
	}{
		{"another app", bindTestAppId, bindTestOtherEnvId},
		{"another env of the same app", bindTestOtherAppId, bindTestEnvId},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ok, err := impl.ResetEnvironmentProperties(5, tc.appId, tc.envId, 2)
			assert.False(t, ok)
			assertNotFound(t, err)
		})
	}
}
