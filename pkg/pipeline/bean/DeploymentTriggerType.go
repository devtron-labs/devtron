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
	"slices"

	apiBean "github.com/devtron-labs/devtron/api/bean"
	"github.com/devtron-labs/devtron/internal/sql/models"
)

// DeploymentTriggerType is the user facing kind of a DEPLOY stage trigger in deployment history.
type DeploymentTriggerType string

const (
	DeploymentTriggerTypeDeploy      DeploymentTriggerType = "DEPLOY"
	DeploymentTriggerTypeRollback    DeploymentTriggerType = "ROLLBACK"
	DeploymentTriggerTypeHibernate   DeploymentTriggerType = "HIBERNATE"
	DeploymentTriggerTypeUnHibernate DeploymentTriggerType = "UNHIBERNATE"
)

// GetDeploymentTriggerType maps the deployment_type persisted in pipeline_config_override
// to the trigger type shown in deployment history. Unknown types map to empty.
func GetDeploymentTriggerType(deploymentType models.DeploymentType) DeploymentTriggerType {
	switch deploymentType {
	case models.DEPLOYMENTTYPE_DEPLOY:
		return DeploymentTriggerTypeDeploy
	case models.DEPLOYMENTTYPE_ROLLBACK:
		return DeploymentTriggerTypeRollback
	case models.DEPLOYMENTTYPE_STOP:
		return DeploymentTriggerTypeHibernate
	case models.DEPLOYMENTTYPE_START:
		return DeploymentTriggerTypeUnHibernate
	default:
		return ""
	}
}

// IsDeployStage reports whether the runner is a DEPLOY stage runner linked to a cd workflow and pipeline.
func (w CdWorkflowWithArtifact) IsDeployStage() bool {
	return w.WorkflowType == apiBean.CD_WORKFLOW_TYPE_DEPLOY.String() && w.CdWorkflowId > 0 && w.PipelineId > 0
}

// GetDeployStageLookupIds returns the unique pipeline ids and cd workflow ids of the DEPLOY stage runners.
func GetDeployStageLookupIds(workflows []CdWorkflowWithArtifact) (pipelineIds []int, cdWorkflowIds []int) {
	for _, workflow := range workflows {
		if !workflow.IsDeployStage() {
			continue
		}
		pipelineIds = append(pipelineIds, workflow.PipelineId)
		cdWorkflowIds = append(cdWorkflowIds, workflow.CdWorkflowId)
	}
	slices.Sort(pipelineIds)
	slices.Sort(cdWorkflowIds)
	return slices.Compact(pipelineIds), slices.Compact(cdWorkflowIds)
}

// WithDeploymentTriggerTypes returns a copy of workflows where each DEPLOY stage runner carries the trigger type
// of its cd workflow. Pre/post runners and cd workflows missing from deploymentTypeByCdWorkflowId stay empty.
func WithDeploymentTriggerTypes(workflows []CdWorkflowWithArtifact, deploymentTypeByCdWorkflowId map[int]models.DeploymentType) []CdWorkflowWithArtifact {
	if workflows == nil {
		return nil
	}
	result := make([]CdWorkflowWithArtifact, len(workflows))
	for i, workflow := range workflows {
		if workflow.IsDeployStage() {
			if deploymentType, ok := deploymentTypeByCdWorkflowId[workflow.CdWorkflowId]; ok {
				workflow.DeploymentTriggerType = GetDeploymentTriggerType(deploymentType)
			}
		}
		result[i] = workflow
	}
	return result
}
