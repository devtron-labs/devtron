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

package casbin

const (
	ResourceCluster           = "cluster"
	ResourceGlobalEnvironment = "global-environment"
	ResourceEnvironment       = "environment"
	ResourceGit               = "git"
	ResourceDocker            = "docker"
	ResourceMigrate           = "migrate"
	ResourceUser              = "user"
	ResourceNotification      = "notification"
	ResourceTemplate          = "template"
	ResourceTerminal          = "terminal"

	ResourceProjects     = "projects"
	ResourceApplications = "applications"
	ResourceDockerAuto   = "docker-auto"
	ResourceGitAuto      = "git-auto"

	ResourceAutocomplete = "autocomplete"
	ResourceChartGroup   = "chart-group"

	// ResourceJobs ,ResourceJobsEnv ,ResourceWorkflow these three resources are being used in jobs for rbac.
	ResourceJobs     = "jobs"
	ResourceJobsEnv  = "jobenv"
	ResourceWorkflow = "workflow"

	ResourceTeam    = "team"
	ResourceAdmin   = "admin"
	ResourceGlobal  = "global-resource"
	ResourceHelmApp = "helm-app"

	// ResourceArgoApp, ResourceFluxApp are used for app-level RBAC on external
	// Argo CD / Flux CD applications. Object shape is <clusterName>__<namespace>/<appName>.
	ResourceArgoApp = "argo-app"
	ResourceFluxApp = "flux-app"

	ActionGet       = "get"
	ActionCreate    = "create"
	ActionUpdate    = "update"
	ActionDelete    = "delete"
	ActionSync      = "sync"
	ActionTrigger   = "trigger"
	ActionNotify    = "notify"
	ActionExec      = "exec"
	// ActionCreateApp and ActionDeleteApp gate the application-entity lifecycle (create/delete an app),
	// decoupled from ActionCreate/ActionDelete which also gate pipeline/workflow/config operations.
	// admin/manager/super-admin keep app lifecycle via their wildcard (`*`) action policies.
	// Values are lowercase: the casbin store normalizes policy actions to lowercase (AddPolicy ->
	// strings.ToLower), while enforcement passes the action unchanged, so the constant must already be
	// lowercase to match a stored grant.
	ActionCreateApp = "createapp"
	ActionDeleteApp = "deleteapp"
	// ActionCreatePipeline and ActionDeletePipeline gate CI/CD pipeline and workflow lifecycle
	// (create/delete), decoupled from ActionCreate/ActionUpdate/ActionDelete which continue to gate
	// config editing. admin/manager/super-admin keep lifecycle via their wildcard (`*`) action policies.
	// Lowercase for the same store-normalization reason as ActionCreateApp above.
	ActionCreatePipeline = "createpipeline"
	ActionDeletePipeline = "deletepipeline"
	// ActionUpdatePipeline gates editing the settings of existing CI/CD pipelines of a devtron app (pre/post
	// stages, strategy, trigger type), decoupled from ActionUpdate which continues to gate config editing.
	// Only enforced when ENFORCE_UPDATE_PIPELINE_RBAC is enabled. admin/manager/super-admin pass via their
	// wildcard (`*`). Lowercase for the same store-normalization reason as ActionCreateApp above.
	ActionUpdatePipeline = "updatepipeline"

	ClusterResourceRegex         = "%s/%s"    // {cluster}/{namespace}
	ClusterObjectRegex           = "%s/%s/%s" // {groupName}/{kindName}/{objectName}
	ClusterEmptyGroupPlaceholder = "k8sempty"
)
