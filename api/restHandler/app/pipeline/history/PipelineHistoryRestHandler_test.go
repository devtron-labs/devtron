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

package history

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/devtron-labs/devtron/internal/sql/repository/pipelineConfig"
	"github.com/devtron-labs/devtron/internal/util"
	"github.com/devtron-labs/devtron/pkg/auth/authorisation/casbin"
	"github.com/devtron-labs/devtron/pkg/auth/user"
	history2 "github.com/devtron-labs/devtron/pkg/pipeline/history"
	"github.com/devtron-labs/devtron/pkg/pipeline/history/bean"
	"github.com/devtron-labs/devtron/util/rbac"
	"github.com/go-pg/pg"
	"github.com/gorilla/mux"
	"github.com/stretchr/testify/assert"
)

const (
	historyTestAppId           = 1
	historyTestOwnPipelineId   = 7
	historyTestOtherPipelineId = 8 // belongs to another app
)

// fakes embed the interfaces and implement only the methods used by the history handlers

type historyFakeUserService struct{ user.UserService }

func (f *historyFakeUserService) GetLoggedInUser(r *http.Request) (int32, error) {
	return 2, nil
}

// historyFakeEnforcer allows everything on the caller's app, so only the pipeline check can reject a request
type historyFakeEnforcer struct{ casbin.Enforcer }

func (f *historyFakeEnforcer) Enforce(token string, resource string, action string, resourceItem string) bool {
	return true
}

type historyFakeEnforcerUtil struct{ rbac.EnforcerUtil }

func (f *historyFakeEnforcerUtil) GetAppRBACNameByAppId(appId int) string {
	return "team/app"
}

type historyFakePipelineRepository struct {
	pipelineConfig.PipelineRepository
}

func (f *historyFakePipelineRepository) FindByIdEvenIfInactive(id int) (*pipelineConfig.Pipeline, error) {
	switch id {
	case historyTestOwnPipelineId:
		return &pipelineConfig.Pipeline{Id: id, AppId: historyTestAppId}, nil
	case historyTestOtherPipelineId:
		return &pipelineConfig.Pipeline{Id: id, AppId: 99}, nil
	}
	return &pipelineConfig.Pipeline{}, pg.ErrNoRows
}

type historyFakeDeployedConfigService struct {
	history2.DeployedConfigurationHistoryService
	calledForPipelines []int
}

func (f *historyFakeDeployedConfigService) GetDeployedConfigurationByWfrId(ctx context.Context, pipelineId, wfrId int) ([]*bean.DeploymentConfigurationDto, error) {
	f.calledForPipelines = append(f.calledForPipelines, pipelineId)
	return nil, nil
}

func (f *historyFakeDeployedConfigService) GetDeployedHistoryComponentList(pipelineId, baseConfigId int, historyComponent, historyComponentName string) ([]*bean.DeployedHistoryComponentMetadataDto, error) {
	f.calledForPipelines = append(f.calledForPipelines, pipelineId)
	return nil, nil
}

func (f *historyFakeDeployedConfigService) GetDeployedHistoryComponentDetail(ctx context.Context, pipelineId, id int, historyComponent, historyComponentName string, userHasAdminAccess bool) (*bean.HistoryDetailDto, error) {
	f.calledForPipelines = append(f.calledForPipelines, pipelineId)
	return nil, nil
}

func (f *historyFakeDeployedConfigService) GetAllDeployedConfigurationByPipelineIdAndLatestWfrId(ctx context.Context, pipelineId int, userHasAdminAccess bool) (*bean.AllDeploymentConfigurationDetail, error) {
	f.calledForPipelines = append(f.calledForPipelines, pipelineId)
	return nil, nil
}

func (f *historyFakeDeployedConfigService) GetAllDeployedConfigurationByPipelineIdAndWfrId(ctx context.Context, pipelineId, wfrId int, userHasAdminAccess bool) (*bean.AllDeploymentConfigurationDetail, error) {
	f.calledForPipelines = append(f.calledForPipelines, pipelineId)
	return nil, nil
}

func TestPipelineHistoryHandlersCheckPipelineBelongsToApp(t *testing.T) {
	// error responses are logged through the global logger, so it has to be initialised
	logger, err := util.NewSugardLogger()
	if err != nil {
		t.Fatal(err)
	}
	const query = "?historyComponent=CONFIGMAP&historyComponentName=cm&baseConfigurationId=1"
	endpoints := []struct {
		name  string
		route string
		url   func(pipelineId string) string
		h     func(handler *PipelineHistoryRestHandlerImpl) http.HandlerFunc
	}{
		{
			name:  "deployed configuration for workflow",
			route: "/deployed-configuration/{appId}/{pipelineId}/{wfrId}",
			url:   func(p string) string { return "/deployed-configuration/1/" + p + "/5" },
			h: func(h *PipelineHistoryRestHandlerImpl) http.HandlerFunc {
				return h.FetchDeployedConfigurationsForWorkflow
			},
		},
		{
			name:  "deployed component list",
			route: "/deployed-component/list/{appId}/{pipelineId}",
			url:   func(p string) string { return "/deployed-component/list/1/" + p + query },
			h: func(h *PipelineHistoryRestHandlerImpl) http.HandlerFunc {
				return h.FetchDeployedHistoryComponentList
			},
		},
		{
			name:  "deployed component detail",
			route: "/deployed-component/detail/{appId}/{pipelineId}/{id}",
			url:   func(p string) string { return "/deployed-component/detail/1/" + p + "/3" + query },
			h: func(h *PipelineHistoryRestHandlerImpl) http.HandlerFunc {
				return h.FetchDeployedHistoryComponentDetail
			},
		},
		{
			name:  "latest deployed configuration",
			route: "/deployed-configuration/latest/deployed/{appId}/{pipelineId}",
			url:   func(p string) string { return "/deployed-configuration/latest/deployed/1/" + p },
			h: func(h *PipelineHistoryRestHandlerImpl) http.HandlerFunc {
				return h.GetAllDeployedConfigurationHistoryForLatestWfrIdForPipeline
			},
		},
		{
			name:  "deployed configuration for wfr",
			route: "/deployed-configuration/all/{appId}/{pipelineId}/{wfrId}",
			url:   func(p string) string { return "/deployed-configuration/all/1/" + p + "/5" },
			h: func(h *PipelineHistoryRestHandlerImpl) http.HandlerFunc {
				return h.GetAllDeployedConfigurationHistoryForSpecificWfrIdForPipeline
			},
		},
	}
	cases := []struct {
		name       string
		pipelineId string
		wantStatus int
		wantCalled bool
	}{
		{name: "pipeline of the requested app", pipelineId: "7", wantStatus: http.StatusOK, wantCalled: true},
		{name: "pipeline of another app", pipelineId: "8", wantStatus: http.StatusNotFound},
		{name: "pipeline that does not exist", pipelineId: "9", wantStatus: http.StatusNotFound},
	}
	for _, ep := range endpoints {
		for _, tc := range cases {
			t.Run(ep.name+"/"+tc.name, func(t *testing.T) {
				historyService := &historyFakeDeployedConfigService{}
				handler := NewPipelineHistoryRestHandlerImpl(logger, &historyFakeUserService{}, &historyFakeEnforcer{},
					nil, nil, nil, nil, nil, &historyFakeEnforcerUtil{}, historyService, &historyFakePipelineRepository{})
				router := mux.NewRouter()
				router.Path(ep.route).HandlerFunc(ep.h(handler)).Methods("GET")

				req := httptest.NewRequest(http.MethodGet, ep.url(tc.pipelineId), nil)
				req.Header.Set("token", "app-admin")
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, req)

				assert.Equal(t, tc.wantStatus, rec.Code)
				if tc.wantCalled {
					assert.Equal(t, []int{historyTestOwnPipelineId}, historyService.calledForPipelines)
				} else {
					assert.Empty(t, historyService.calledForPipelines)
				}
			})
		}
	}
}
