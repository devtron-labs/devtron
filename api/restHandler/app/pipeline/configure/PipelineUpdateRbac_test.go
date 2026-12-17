/*
 * Copyright (c) 2024. Devtron Inc.
 */

package configure

import (
	"testing"

	"github.com/devtron-labs/devtron/internal/sql/repository/helper"
	"github.com/devtron-labs/devtron/pkg/auth/authorisation/casbin"
	"github.com/devtron-labs/devtron/pkg/bean"
	"github.com/devtron-labs/devtron/util/rbac"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

// fakes embed the interfaces and implement only the methods used by the updatepipeline helpers

type purFakeEnforcer struct {
	casbin.Enforcer
	allow bool
	calls []string
}

func (f *purFakeEnforcer) Enforce(token string, resource string, action string, resourceItem string) bool {
	f.calls = append(f.calls, resource+"|"+action+"|"+resourceItem)
	return f.allow
}

type purFakeEnforcerUtil struct{ rbac.EnforcerUtil }

func (f *purFakeEnforcerUtil) GetAppRBACName(appName string) string { return "team/" + appName }

func newPurHandler(enforced bool, enforcer *purFakeEnforcer) *PipelineConfigRestHandlerImpl {
	return &PipelineConfigRestHandlerImpl{
		Logger:                       zap.NewNop().Sugar(),
		enforcer:                     enforcer,
		enforcerUtil:                 &purFakeEnforcerUtil{},
		pipelineRestHandlerEnvConfig: &PipelineRestHandlerEnvConfig{EnforceUpdatePipelineRbac: enforced},
	}
}

var purDevtronApp = &bean.CreateAppDTO{Id: 1, AppName: "app", AppType: helper.CustomApp}
var purJobApp = &bean.CreateAppDTO{Id: 2, AppName: "job", AppType: helper.Job}

func TestActionUpdatePipelineIsLowercase(t *testing.T) {
	assert.Equal(t, "updatepipeline", casbin.ActionUpdatePipeline)
}

func TestHasPipelineUpdateAccess(t *testing.T) {
	tests := []struct {
		name      string
		enforced  bool
		allow     bool
		app       *bean.CreateAppDTO
		want      bool
		wantCalls []string
	}{
		{name: "flag off passes without enforcing", enforced: false, allow: false, app: purDevtronApp, want: true},
		{name: "flag on and granted", enforced: true, allow: true, app: purDevtronApp, want: true,
			wantCalls: []string{"applications|updatepipeline|team/app"}},
		{name: "flag on and not granted", enforced: true, allow: false, app: purDevtronApp, want: false,
			wantCalls: []string{"applications|updatepipeline|team/app"}},
		{name: "job apps are not gated", enforced: true, allow: false, app: purJobApp, want: true},
		{name: "nil app fails closed when enforced", enforced: true, allow: true, app: nil, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			enforcer := &purFakeEnforcer{allow: tt.allow}
			handler := newPurHandler(tt.enforced, enforcer)
			assert.Equal(t, tt.want, handler.hasPipelineUpdateAccess("token", tt.app))
			assert.Equal(t, tt.wantCalls, enforcer.calls)
		})
	}
}
