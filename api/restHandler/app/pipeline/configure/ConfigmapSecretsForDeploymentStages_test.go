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

package configure

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/devtron-labs/devtron/internal/sql/repository/pipelineConfig"
	"github.com/devtron-labs/devtron/internal/util"
	"github.com/devtron-labs/devtron/pkg/app"
	"github.com/devtron-labs/devtron/pkg/auth/authorisation/casbin"
	"github.com/devtron-labs/devtron/pkg/auth/user"
	"github.com/devtron-labs/devtron/pkg/pipeline"
	"github.com/devtron-labs/devtron/util/rbac"
	"github.com/gorilla/mux"
	"github.com/stretchr/testify/assert"
)

const (
	cmcsTestAppId      = 1
	cmcsTestEnvId      = 2
	cmcsTestPipelineId = 7
	cmcsTestAppObject  = "team/app"
)

// fakes embed the interfaces and implement only the methods used by GetConfigmapSecretsForDeploymentStages

type cmcsFakeUserService struct{ user.UserService }

func (f *cmcsFakeUserService) GetLoggedInUser(r *http.Request) (int32, error) {
	if r.Header.Get("token") == "" {
		return 0, nil
	}
	return 2, nil
}

type cmcsFakeEnforcer struct {
	casbin.Enforcer
	allowed map[string]bool // key: resource/action/object
	calls   int
}

func (f *cmcsFakeEnforcer) Enforce(token string, resource string, action string, resourceItem string) bool {
	f.calls++
	return f.allowed[resource+"/"+action+"/"+resourceItem]
}

type cmcsFakeEnforcerUtil struct {
	rbac.EnforcerUtil
	enforcer *cmcsFakeEnforcer
}

func (f *cmcsFakeEnforcerUtil) GetAppRBACNameByAppId(appId int) string {
	return cmcsTestAppObject
}

func (f *cmcsFakeEnforcerUtil) CheckAppRbacForAppOrJob(token, resourceName, action string) bool {
	return f.enforcer.Enforce(token, casbin.ResourceApplications, action, resourceName)
}

type cmcsFakeAppService struct{ app.AppService }

func (f *cmcsFakeAppService) GetConfigMapAndSecretJson(appId int, envId int) ([]byte, error) {
	return []byte(`{
		"maps": [{"name": "app-config", "type": "environment", "data": {"LOG_LEVEL": "debug"}}],
		"secrets": [{"name": "prod-db-secrets", "type": "environment", "data": {"DB_PASSWORD": "c2VjcmV0", "API_KEY": "a2V5"}}]
	}`), nil
}

type cmcsFakePipelineBuilder struct {
	pipeline.PipelineBuilder
	cmcsService pipeline.DevtronAppCMCSService
}

func (f *cmcsFakePipelineBuilder) FindPipelineById(cdPipelineId int) (*pipelineConfig.Pipeline, error) {
	return &pipelineConfig.Pipeline{Id: cdPipelineId, AppId: cmcsTestAppId, EnvironmentId: cmcsTestEnvId}, nil
}

func (f *cmcsFakePipelineBuilder) FetchConfigmapSecretsForCdStages(appId, envId int, userHasAdminAccess bool) (pipeline.ConfigMapSecretsResponse, error) {
	return f.cmcsService.FetchConfigmapSecretsForCdStages(appId, envId, userHasAdminAccess)
}

func TestGetConfigmapSecretsForDeploymentStages(t *testing.T) {
	appGet := casbin.ResourceApplications + "/" + casbin.ActionGet + "/" + cmcsTestAppObject
	appUpdate := casbin.ResourceApplications + "/" + casbin.ActionUpdate + "/" + cmcsTestAppObject
	// error responses are logged through the global logger, so it has to be initialised
	logger, err := util.NewSugardLogger()
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name           string
		token          string
		allowed        map[string]bool
		wantStatus     int
		wantSecretData map[string]string
		wantLogLevel   string
	}{
		{
			name:       "unauthenticated user",
			token:      "",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "user without access on the app",
			token:      "low-priv",
			allowed:    map[string]bool{},
			wantStatus: http.StatusForbidden,
		},
		{
			name:           "user with view access gets masked secret values",
			token:          "viewer",
			allowed:        map[string]bool{appGet: true},
			wantStatus:     http.StatusOK,
			wantSecretData: map[string]string{"DB_PASSWORD": "********", "API_KEY": "********"},
			wantLogLevel:   "debug",
		},
		{
			name:           "user with update access gets secret values",
			token:          "admin",
			allowed:        map[string]bool{appGet: true, appUpdate: true},
			wantStatus:     http.StatusOK,
			wantSecretData: map[string]string{"DB_PASSWORD": "c2VjcmV0", "API_KEY": "a2V5"},
			wantLogLevel:   "debug",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			enforcer := &cmcsFakeEnforcer{allowed: tt.allowed}
			handler := &PipelineConfigRestHandlerImpl{
				Logger:          logger,
				userAuthService: &cmcsFakeUserService{},
				enforcer:        enforcer,
				enforcerUtil:    &cmcsFakeEnforcerUtil{enforcer: enforcer},
				pipelineBuilder: &cmcsFakePipelineBuilder{
					cmcsService: pipeline.NewDevtronAppCMCSServiceImpl(logger, &cmcsFakeAppService{}, nil),
				},
			}
			router := mux.NewRouter()
			router.Path("/orchestrator/app/cd/configmap-secrets/{pipelineId}").
				HandlerFunc(handler.GetConfigmapSecretsForDeploymentStages).Methods("GET")

			req := httptest.NewRequest(http.MethodGet, "/orchestrator/app/cd/configmap-secrets/7", nil)
			if tt.token != "" {
				req.Header.Set("token", tt.token)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			assert.Equal(t, tt.wantStatus, rec.Code)
			if tt.wantStatus != http.StatusOK {
				assert.NotContains(t, rec.Body.String(), "c2VjcmV0")
				return
			}
			var body struct {
				Result struct {
					Maps []struct {
						Data map[string]string `json:"data"`
					} `json:"maps"`
					Secrets []struct {
						Name string            `json:"name"`
						Data map[string]string `json:"data"`
					} `json:"secrets"`
				} `json:"result"`
			}
			assert.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			assert.Len(t, body.Result.Secrets, 1)
			assert.Equal(t, "prod-db-secrets", body.Result.Secrets[0].Name)
			assert.Equal(t, tt.wantSecretData, body.Result.Secrets[0].Data)
			assert.Equal(t, tt.wantLogLevel, body.Result.Maps[0].Data["LOG_LEVEL"])
		})
	}
}
