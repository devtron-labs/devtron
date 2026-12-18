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

	apiBean "github.com/devtron-labs/devtron/api/bean"
	"github.com/devtron-labs/devtron/internal/sql/models"
	"github.com/stretchr/testify/assert"
)

func TestGetDeploymentTriggerType(t *testing.T) {
	tests := []struct {
		name           string
		deploymentType models.DeploymentType
		want           DeploymentTriggerType
	}{
		{"deploy", models.DEPLOYMENTTYPE_DEPLOY, DeploymentTriggerTypeDeploy},
		{"rollback", models.DEPLOYMENTTYPE_ROLLBACK, DeploymentTriggerTypeRollback},
		{"hibernate", models.DEPLOYMENTTYPE_STOP, DeploymentTriggerTypeHibernate},
		{"un-hibernate", models.DEPLOYMENTTYPE_START, DeploymentTriggerTypeUnHibernate},
		{"unknown", models.DEPLOYMENTTYPE_UNKNOWN, ""},
		{"out of range", models.DeploymentType(99), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, GetDeploymentTriggerType(tt.deploymentType))
		})
	}
}

func deployRunner(id, cdWorkflowId, pipelineId int) CdWorkflowWithArtifact {
	return CdWorkflowWithArtifact{Id: id, CdWorkflowId: cdWorkflowId, PipelineId: pipelineId, WorkflowType: apiBean.CD_WORKFLOW_TYPE_DEPLOY.String()}
}

func TestGetDeployStageLookupIds(t *testing.T) {
	workflows := []CdWorkflowWithArtifact{
		deployRunner(1, 30, 7),
		deployRunner(2, 10, 5),
		deployRunner(3, 10, 5), // same cd workflow re-run: deduplicated
		{Id: 4, CdWorkflowId: 40, PipelineId: 7, WorkflowType: apiBean.CD_WORKFLOW_TYPE_PRE.String()},
		{Id: 5, CdWorkflowId: 50, PipelineId: 7, WorkflowType: apiBean.CD_WORKFLOW_TYPE_POST.String()},
		deployRunner(6, 0, 7),  // no cd workflow: skipped
		deployRunner(7, 60, 0), // no pipeline: skipped
	}
	pipelineIds, cdWorkflowIds := GetDeployStageLookupIds(workflows)
	assert.Equal(t, []int{5, 7}, pipelineIds)
	assert.Equal(t, []int{10, 30}, cdWorkflowIds)
}

func TestGetDeployStageLookupIds_NoDeployRunners(t *testing.T) {
	pipelineIds, cdWorkflowIds := GetDeployStageLookupIds([]CdWorkflowWithArtifact{
		{Id: 1, CdWorkflowId: 10, PipelineId: 5, WorkflowType: apiBean.CD_WORKFLOW_TYPE_PRE.String()},
	})
	assert.Empty(t, pipelineIds)
	assert.Empty(t, cdWorkflowIds)
}

func TestWithDeploymentTriggerTypes(t *testing.T) {
	preRunner := CdWorkflowWithArtifact{Id: 5, CdWorkflowId: 10, PipelineId: 5, WorkflowType: apiBean.CD_WORKFLOW_TYPE_PRE.String()}
	workflows := []CdWorkflowWithArtifact{
		deployRunner(1, 10, 5),
		deployRunner(2, 20, 5),
		deployRunner(3, 30, 5),
		deployRunner(4, 40, 5),
		preRunner,              // same cd workflow as a deploy runner, but pre stage: stays empty
		deployRunner(6, 99, 5), // no pipeline_config_override row (e.g. failed before release): stays empty
	}
	deploymentTypeByCdWorkflowId := map[int]models.DeploymentType{
		10: models.DEPLOYMENTTYPE_DEPLOY,
		20: models.DEPLOYMENTTYPE_ROLLBACK,
		30: models.DEPLOYMENTTYPE_STOP,
		40: models.DEPLOYMENTTYPE_START,
	}

	got := WithDeploymentTriggerTypes(workflows, deploymentTypeByCdWorkflowId)

	want := []DeploymentTriggerType{
		DeploymentTriggerTypeDeploy,
		DeploymentTriggerTypeRollback,
		DeploymentTriggerTypeHibernate,
		DeploymentTriggerTypeUnHibernate,
		"",
		"",
	}
	assert.Len(t, got, len(want))
	for i := range want {
		assert.Equal(t, want[i], got[i].DeploymentTriggerType, "runner id %d", got[i].Id)
		assert.Equal(t, workflows[i].Id, got[i].Id, "order must be preserved")
	}
	for _, workflow := range workflows {
		assert.Empty(t, workflow.DeploymentTriggerType, "input must not be mutated")
	}
}

func TestWithDeploymentTriggerTypes_NilInput(t *testing.T) {
	assert.Nil(t, WithDeploymentTriggerTypes(nil, map[int]models.DeploymentType{1: models.DEPLOYMENTTYPE_DEPLOY}))
}
