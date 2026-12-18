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
	"github.com/devtron-labs/devtron/internal/sql/models"
	pipelineBean "github.com/devtron-labs/devtron/pkg/pipeline/bean"
)

// withDeploymentTriggerTypes returns workflows with DeploymentTriggerType (deploy / rollback / hibernate / un-hibernate)
// set on DEPLOY stage runners, read from pipeline_config_override.deployment_type.
func (impl *CdHandlerImpl) withDeploymentTriggerTypes(workflows []pipelineBean.CdWorkflowWithArtifact) ([]pipelineBean.CdWorkflowWithArtifact, error) {
	pipelineIds, cdWorkflowIds := pipelineBean.GetDeployStageLookupIds(workflows)
	if len(cdWorkflowIds) == 0 {
		return workflows, nil
	}
	overrides, err := impl.pipelineOverrideRepository.GetLatestDeploymentTypeByCdWorkflowIds(pipelineIds, cdWorkflowIds)
	if err != nil {
		impl.Logger.Errorw("error in fetching deployment type by cd workflow ids", "cdWorkflowIds", cdWorkflowIds, "err", err)
		return workflows, err
	}
	deploymentTypeByCdWorkflowId := make(map[int]models.DeploymentType, len(overrides))
	for _, override := range overrides {
		deploymentTypeByCdWorkflowId[override.CdWorkflowId] = override.DeploymentType
	}
	return pipelineBean.WithDeploymentTriggerTypes(workflows, deploymentTypeByCdWorkflowId), nil
}
