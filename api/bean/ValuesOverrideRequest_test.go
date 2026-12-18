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

package bean

import (
	"testing"

	"github.com/devtron-labs/devtron/internal/sql/models"
	"github.com/stretchr/testify/assert"
)

func TestValuesOverrideRequest_ResolveDeploymentType(t *testing.T) {
	rollback := func() ValuesOverrideRequest {
		return ValuesOverrideRequest{
			IsRollbackDeployment:                  true,
			DeploymentWithConfig:                  DEPLOYMENT_CONFIG_TYPE_SPECIFIC_TRIGGER,
			WfrIdForDeploymentWithSpecificTrigger: 42,
		}
	}
	tests := []struct {
		name         string
		request      func() ValuesOverrideRequest
		wantRollback bool
		want         models.DeploymentType
	}{
		{
			name: "plain deploy defaults to DEPLOY",
			request: func() ValuesOverrideRequest {
				return ValuesOverrideRequest{DeploymentWithConfig: DEPLOYMENT_CONFIG_TYPE_LAST_SAVED}
			},
			want: models.DEPLOYMENTTYPE_DEPLOY,
		},
		{
			name:         "rollback to a previous runner is ROLLBACK",
			request:      rollback,
			wantRollback: true,
			want:         models.DEPLOYMENTTYPE_ROLLBACK,
		},
		{
			name: "deploy with a previous runner's config but no rollback flag stays DEPLOY",
			request: func() ValuesOverrideRequest {
				r := rollback()
				r.IsRollbackDeployment = false
				return r
			},
			want: models.DEPLOYMENTTYPE_DEPLOY,
		},
		{
			name: "rollback flag without a target runner stays DEPLOY",
			request: func() ValuesOverrideRequest {
				r := rollback()
				r.WfrIdForDeploymentWithSpecificTrigger = 0
				return r
			},
			want: models.DEPLOYMENTTYPE_DEPLOY,
		},
		{
			name: "rollback flag with last saved config stays DEPLOY",
			request: func() ValuesOverrideRequest {
				r := rollback()
				r.DeploymentWithConfig = DEPLOYMENT_CONFIG_TYPE_LAST_SAVED
				return r
			},
			want: models.DEPLOYMENTTYPE_DEPLOY,
		},
		{
			name:    "explicit hibernate is kept",
			request: func() ValuesOverrideRequest { return ValuesOverrideRequest{DeploymentType: models.DEPLOYMENTTYPE_STOP} },
			want:    models.DEPLOYMENTTYPE_STOP,
		},
		{
			name: "explicit un-hibernate is kept",
			request: func() ValuesOverrideRequest {
				return ValuesOverrideRequest{DeploymentType: models.DEPLOYMENTTYPE_START}
			},
			want: models.DEPLOYMENTTYPE_START,
		},
		{
			name: "explicit type wins over rollback detection",
			request: func() ValuesOverrideRequest {
				r := rollback()
				r.DeploymentType = models.DEPLOYMENTTYPE_DEPLOY
				return r
			},
			wantRollback: true,
			want:         models.DEPLOYMENTTYPE_DEPLOY,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := tt.request()
			assert.Equal(t, tt.wantRollback, request.IsRollbackTrigger())
			assert.Equal(t, tt.want, request.ResolveDeploymentType())
		})
	}
}
