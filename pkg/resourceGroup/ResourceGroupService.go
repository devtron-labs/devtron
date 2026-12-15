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

package resourceGroup

import (
	"context"
	"encoding/json"
	"github.com/devtron-labs/devtron/pkg/devtronResource/read"
	"strings"
	"time"

	"github.com/devtron-labs/devtron/internal/sql/repository"
	appStatusRepo "github.com/devtron-labs/devtron/internal/sql/repository/appStatus"
	"github.com/devtron-labs/devtron/internal/sql/repository/helper"
	"github.com/devtron-labs/devtron/internal/sql/repository/resourceGroup"
	"github.com/devtron-labs/devtron/internal/util"
	"github.com/devtron-labs/devtron/pkg/app"
	"github.com/devtron-labs/devtron/pkg/auth/authorisation/casbin"
	"github.com/devtron-labs/devtron/pkg/devtronResource/bean"
	"github.com/devtron-labs/devtron/pkg/sql"
	"github.com/devtron-labs/devtron/util/rbac"
	"github.com/go-pg/pg"
	"go.uber.org/zap"
)

const (
	HibernatingApplicationsResourceGroupName   = "Hibernating Applications"
	UnhibernatingApplicationsResourceGroupName = "Unhibernating Applications"
)

type ResourceGroupService interface {
	GetActiveResourceGroupList(token string, checkAuthBatch func(token string, appObject []string, action string) map[string]bool, envId int, groupType ResourceGroupType) ([]*ResourceGroupDto, error)
	//GetApplicationsForResourceGroup(appGroupId int) ([]*ApplicationDto, error)
	GetResourceIdsByResourceGroupId(resourceGroupId int) ([]int, error)
	CreateResourceGroup(request *ResourceGroupDto, token string) (*ResourceGroupDto, error)
	UpdateResourceGroup(request *ResourceGroupDto, token string) (*ResourceGroupDto, error)
	CheckResourceGroupPermissions(request *ResourceGroupDto, token string) (bool, error)
	DeleteResourceGroup(resourceGroupId int, groupType ResourceGroupType, token string, checkAuthBatch func(token string, appObject []string, action string) map[string]bool) (bool, error)
}
type ResourceGroupServiceImpl struct {
	logger                              *zap.SugaredLogger
	resourceGroupRepository             resourceGroup.ResourceGroupRepository
	resourceGroupMappingRepository      resourceGroup.ResourceGroupMappingRepository
	enforcerUtil                        rbac.EnforcerUtil
	devtronResourceSearchableKeyService read.DevtronResourceSearchableKeyService
	appStatusRepository                 appStatusRepo.AppStatusRepository
	appListingRepository                repository.AppListingRepository
}

func NewResourceGroupServiceImpl(logger *zap.SugaredLogger, resourceGroupRepository resourceGroup.ResourceGroupRepository,
	resourceGroupMappingRepository resourceGroup.ResourceGroupMappingRepository, enforcerUtil rbac.EnforcerUtil,
	devtronResourceSearchableKeyService read.DevtronResourceSearchableKeyService,
	appStatusRepository appStatusRepo.AppStatusRepository, appListingRepository repository.AppListingRepository) *ResourceGroupServiceImpl {
	return &ResourceGroupServiceImpl{
		logger:                              logger,
		resourceGroupRepository:             resourceGroupRepository,
		resourceGroupMappingRepository:      resourceGroupMappingRepository,
		enforcerUtil:                        enforcerUtil,
		devtronResourceSearchableKeyService: devtronResourceSearchableKeyService,
		appStatusRepository:                 appStatusRepository,
		appListingRepository:                appListingRepository,
	}
}

type ResourceGroupingRequest struct {
	ResourceGroupId   int
	ParentResourceId  int
	ResourceGroupType ResourceGroupType
	ResourceIds       []int                                                                                         `json:"appIds,omitempty"`
	CheckAuthBatch    func(token string, appObject []string, envObject []string) (map[string]bool, map[string]bool) `json:"-"`
	Ctx               context.Context                                                                               `json:"-"`
	UserId            int32                                                                                         `json:"-"`
}

type ResourceGroupType string

const (
	APP_GROUP ResourceGroupType = "app-group"
	ENV_GROUP ResourceGroupType = "env-group"
)

func (groupType ResourceGroupType) getResourceKey(resourceKeyToId map[bean.DevtronResourceSearchableKeyName]int) int {
	switch groupType {
	case ENV_GROUP:
		return resourceKeyToId[bean.DEVTRON_RESOURCE_SEARCHABLE_KEY_ENV_ID]
	case APP_GROUP:
		return resourceKeyToId[bean.DEVTRON_RESOURCE_SEARCHABLE_KEY_APP_ID]
	}
	return 0
}

func (groupType ResourceGroupType) getMappedResourceKey(resourceKeyToId map[bean.DevtronResourceSearchableKeyName]int) int {
	switch groupType {
	case ENV_GROUP:
		return resourceKeyToId[bean.DEVTRON_RESOURCE_SEARCHABLE_KEY_APP_ID]
	case APP_GROUP:
		return resourceKeyToId[bean.DEVTRON_RESOURCE_SEARCHABLE_KEY_ENV_ID]
	}
	return 0
}

func (groupType ResourceGroupType) getResourceFromRbacObject(object string, envObjectToName map[string]string) string {
	switch groupType {
	case ENV_GROUP:
		return envObjectToName[object]
	case APP_GROUP:
		return strings.Split(object, "/")[1]
	}
	return ""
}

type ResourceGroupDto struct {
	Id               int                                                                   `json:"id,omitempty"`
	Name             string                                                                `json:"name,omitempty" validate:"required,max=30,name-component"`
	Description      string                                                                `json:"description,omitempty" validate:"max=50"`
	ResourceIds      []int                                                                 `json:"resourceIds"`
	Active           bool                                                                  `json:"active,omitempty"`
	ParentResourceId int                                                                   `json:"parentResourceId"`
	GroupType        ResourceGroupType                                                     `json:"groupType,omitempty"`
	UserId           int32                                                                 `json:"-"`
	CheckAuthBatch   func(token string, appObject []string, action string) map[string]bool `json:"-"`

	// FilterCriteria, when set, makes this a dynamic (filter-based) group: membership is
	// resolved live from these criteria instead of ResourceIds/AppIds, and no
	// resource_group_mapping rows are materialized. Only supported for GroupType == APP_GROUP.
	FilterCriteria *FilterCriteria `json:"filterCriteria,omitempty"`

	//for backward compatibility
	AppIds        []int `json:"appIds,omitempty"`
	EnvironmentId int   `json:"environmentId,omitempty"`
}

// FilterCriteria is the persisted definition of a dynamic app-group: the same three filters
// (app status/project/tags) Application Groups' Overview tab uses, reused as-is so membership
// semantics never drift between "view filtered" and "save this filter as a group".
type FilterCriteria struct {
	AppStatuses []string           `json:"appStatuses,omitempty"`
	Teams       []int              `json:"teams,omitempty"`
	TagFilters  []helper.TagFilter `json:"tagFilters,omitempty" validate:"omitempty,dive"`
}

func (impl *ResourceGroupServiceImpl) CreateResourceGroup(request *ResourceGroupDto, token string) (*ResourceGroupDto, error) {

	if request.FilterCriteria != nil {
		if request.GroupType != APP_GROUP {
			return nil, &util.ApiError{Code: "400", HttpStatusCode: 400, UserMessage: "filter-based groups are only supported for app-group"}
		}
		if err := app.ValidateTagFilters(request.FilterCriteria.TagFilters); err != nil {
			return nil, &util.ApiError{Code: "400", HttpStatusCode: 400, UserMessage: err.Error()}
		}
		request.FilterCriteria.TagFilters = app.NormalizeTagFilters(request.FilterCriteria.TagFilters)
	}

	resourceKeyToId := impl.devtronResourceSearchableKeyService.GetAllSearchableKeyNameIdMap()
	err := impl.checkAuthForResourceGroup(request, casbin.ActionCreate, token)
	if err != nil {
		return nil, err
	}

	dbConnection := impl.resourceGroupRepository.GetConnection()
	tx, err := dbConnection.Begin()
	if err != nil {
		return nil, err
	}
	// Rollback tx on error.
	defer tx.Rollback()
	existingModel, err := impl.resourceGroupRepository.FindByNameAndParentResource(request.Name, request.ParentResourceId, request.GroupType.getResourceKey(resourceKeyToId))
	if err != nil && err != pg.ErrNoRows {
		impl.logger.Errorw("error in getting group", "error", err)
		return nil, err
	}

	if err == nil && existingModel.Id > 0 {
		if existingModel.Name == request.Name {
			err = &util.ApiError{Code: "409", HttpStatusCode: 409, UserMessage: "group name already exists"}
			return nil, err
		}
	}

	model := &resourceGroup.ResourceGroup{
		Name:        request.Name,
		Description: request.Description,
		ResourceId:  request.ParentResourceId,
		ResourceKey: request.GroupType.getResourceKey(resourceKeyToId),
		Active:      true,
		AuditLog:    sql.AuditLog{CreatedOn: time.Now(), CreatedBy: request.UserId, UpdatedBy: request.UserId, UpdatedOn: time.Now()},
	}
	if request.FilterCriteria != nil {
		criteriaJson, err := json.Marshal(request.FilterCriteria)
		if err != nil {
			impl.logger.Errorw("error in marshalling filter criteria", "error", err)
			return nil, err
		}
		model.FilterCriteria = string(criteriaJson)
	}

	_, err = impl.resourceGroupRepository.Save(model, tx)
	if err != nil {
		impl.logger.Errorw("error in creating resource group", "error", err)
		return nil, err
	}

	// Dynamic (filter-based) groups materialize no resource_group_mapping rows -- membership is
	// always resolved live, from FilterCriteria.
	if request.FilterCriteria == nil {
		for _, resourceId := range request.ResourceIds {
			mapping := &resourceGroup.ResourceGroupMapping{
				ResourceGroupId: model.Id,
				ResourceId:      resourceId,
				ResourceKey:     request.GroupType.getMappedResourceKey(resourceKeyToId), //resourceKeyToId[mappedResource.ResourceKey],
				AuditLog:        sql.AuditLog{CreatedOn: time.Now(), CreatedBy: request.UserId, UpdatedBy: request.UserId, UpdatedOn: time.Now()},
			}
			_, err = impl.resourceGroupMappingRepository.Save(mapping, tx)
			if err != nil {
				impl.logger.Errorw("error in creating resource group", "error", err)
				return nil, err
			}
		}
	}

	request.Id = model.Id
	err = tx.Commit()
	if err != nil {
		return nil, err
	}

	return request, nil
}

func (impl *ResourceGroupServiceImpl) UpdateResourceGroup(request *ResourceGroupDto, token string) (*ResourceGroupDto, error) {

	if request.FilterCriteria != nil {
		if request.GroupType != APP_GROUP {
			return nil, &util.ApiError{Code: "400", HttpStatusCode: 400, UserMessage: "filter-based groups are only supported for app-group"}
		}
		if err := app.ValidateTagFilters(request.FilterCriteria.TagFilters); err != nil {
			return nil, &util.ApiError{Code: "400", HttpStatusCode: 400, UserMessage: err.Error()}
		}
		request.FilterCriteria.TagFilters = app.NormalizeTagFilters(request.FilterCriteria.TagFilters)
	}

	resourceKeyToId := impl.devtronResourceSearchableKeyService.GetAllSearchableKeyNameIdMap()

	// fetching existing resourceIds in resource group -- only meaningful for a static group;
	// for a dynamic (FilterCriteria) group these mapping rows, if any (e.g. left over from
	// before it was converted to dynamic), are deleted below rather than diffed against.
	mappings, err := impl.resourceGroupMappingRepository.FindByResourceGroupId(request.Id)
	if err != nil && err != pg.ErrNoRows {
		impl.logger.Errorw("error in getting group mappings", "error", err, "id", request.Id)
		return nil, err
	}

	dbConnection := impl.resourceGroupRepository.GetConnection()
	tx, err := dbConnection.Begin()
	if err != nil {
		return nil, err
	}
	// Rollback tx on error.
	defer tx.Rollback()
	existingModel, err := impl.resourceGroupRepository.FindById(request.Id)
	if err != nil {
		impl.logger.Errorw("error in getting resource group", "error", err, "id", request.Id)
		return nil, err
	}
	request.ParentResourceId = existingModel.ResourceId
	err = impl.checkAuthForResourceGroup(request, casbin.ActionUpdate, token)
	if err != nil {
		return nil, err
	}

	if existingModel != nil && existingModel.Id > 0 {
		existingModel.Description = request.Description
		existingModel.Active = true
		existingModel.UpdatedOn = time.Now()
		existingModel.UpdatedBy = request.UserId
		if request.FilterCriteria != nil {
			criteriaJson, err := json.Marshal(request.FilterCriteria)
			if err != nil {
				impl.logger.Errorw("error in marshalling filter criteria", "error", err)
				return nil, err
			}
			existingModel.FilterCriteria = string(criteriaJson)
		} else {
			// Switching back to (or staying) a static group: clear any previously-saved criteria.
			existingModel.FilterCriteria = ""
		}
		err = impl.resourceGroupRepository.Update(existingModel, tx)
		if err != nil {
			impl.logger.Errorw("error in updating app group", "error", err)
			return nil, err
		}
	}

	if request.FilterCriteria != nil {
		// Dynamic group: no resource_group_mapping rows at all. Delete any left over from
		// before this group was converted from static to dynamic.
		for _, mapping := range mappings {
			err = impl.resourceGroupMappingRepository.Delete(mapping, tx)
			if err != nil {
				impl.logger.Errorw("error in deleting resource group mapping", "error", err)
				return nil, err
			}
		}
	} else {
		requestedResourceIds := make(map[int]int)
		for _, resourceId := range request.ResourceIds {
			requestedResourceIds[resourceId] = resourceId
			//appIdsForAuthorization[appId] = appId
		}
		requestedToEliminate := make(map[int]*resourceGroup.ResourceGroupMapping)
		existingResourceIds := make(map[int]int)
		for _, mapping := range mappings {
			existingResourceIds[mapping.ResourceId] = mapping.ResourceId
			if _, ok := requestedResourceIds[mapping.ResourceId]; !ok {
				//this resource is not in request, need to eliminate
				requestedToEliminate[mapping.ResourceId] = mapping
			}
			//appIdsForAuthorization[mapping.ResourceId] = mapping.ResourceId
		}

		for _, resourceId := range request.ResourceIds {
			if _, ok := existingResourceIds[resourceId]; ok {
				// app already added in mapping
				continue
			}
			mapping := &resourceGroup.ResourceGroupMapping{
				ResourceGroupId: existingModel.Id,
				ResourceId:      resourceId,
				ResourceKey:     request.GroupType.getMappedResourceKey(resourceKeyToId), //resourceKeyToId[mappedResource.ResourceKey],
				AuditLog:        sql.AuditLog{CreatedOn: time.Now(), CreatedBy: request.UserId, UpdatedBy: request.UserId, UpdatedOn: time.Now()},
			}
			_, err = impl.resourceGroupMappingRepository.Save(mapping, tx)
			if err != nil {
				impl.logger.Errorw("error in creating resource group", "error", err)
				return nil, err
			}
		}

		for _, resourceGroupMapping := range requestedToEliminate {
			err = impl.resourceGroupMappingRepository.Delete(resourceGroupMapping, tx)
			if err != nil {
				impl.logger.Errorw("error in deleting resource group mapping", "error", err)
				return nil, err
			}
		}
	}

	err = tx.Commit()
	if err != nil {
		return nil, err
	}
	return request, nil
}

func (impl *ResourceGroupServiceImpl) GetActiveResourceGroupList(token string, checkAuthBatch func(token string, appObject []string, action string) map[string]bool,
	parentResourceId int, groupType ResourceGroupType) ([]*ResourceGroupDto, error) {
	resourceKeyToId := impl.devtronResourceSearchableKeyService.GetAllSearchableKeyNameIdMap()
	resourceGroupDtos := make([]*ResourceGroupDto, 0)
	var resourceGroupIds []int
	resourceGroups, err := impl.resourceGroupRepository.FindActiveListByParentResource(parentResourceId, groupType.getResourceKey(resourceKeyToId))
	if err != nil && err != pg.ErrNoRows {
		impl.logger.Errorw("error in getting resource group", "error", err, "id", parentResourceId)
		return nil, err
	}
	for _, resourceGroup := range resourceGroups {
		resourceGroupIds = append(resourceGroupIds, resourceGroup.Id)
	}
	// TODO: uncomment below code, once the app status starts getting updated without needing to visit app details page
	/*if groupType == APP_GROUP {
		appStatuses, err := impl.appStatusRepository.GetByEnvId(parentResourceId)
		if err != nil && err != pg.ErrNoRows {
			impl.logger.Errorw("error in getting appStatuses by envId", "err", err, "envId", parentResourceId)
			return nil, err
		}
		hibernatedAppIds := make([]int, 0, len(appStatuses))
		unhibernatedAppIds := make([]int, 0, len(appStatuses))
		for _, appStatus := range appStatuses {
			if appStatus.Status == appStatus2.HealthStatusHibernatingFilter {
				hibernatedAppIds = append(hibernatedAppIds, appStatus.AppId)
			} else {
				unhibernatedAppIds = append(unhibernatedAppIds, appStatus.AppId)
			}
		}
		if len(hibernatedAppIds) > 0 {
			resourceGroupDtos = append(resourceGroupDtos, &ResourceGroupDto{
				Name:             HibernatingApplicationsResourceGroupName,
				ResourceIds:      hibernatedAppIds,
				GroupType:        groupType,
				ParentResourceId: parentResourceId,
				AppIds:           hibernatedAppIds,
				EnvironmentId:    parentResourceId,
			})
		}
		if len(unhibernatedAppIds) > 0 {
			resourceGroupDtos = append(resourceGroupDtos, &ResourceGroupDto{
				Name:             UnhibernatingApplicationsResourceGroupName,
				ResourceIds:      unhibernatedAppIds,
				GroupType:        groupType,
				ParentResourceId: parentResourceId,
				AppIds:           unhibernatedAppIds,
				EnvironmentId:    parentResourceId,
			})
		}
	}*/
	if len(resourceGroupIds) == 0 {
		return resourceGroupDtos, nil
	}
	resourceGroupMappings, err := impl.resourceGroupMappingRepository.FindByResourceGroupIds(resourceGroupIds)
	if err != nil && err != pg.ErrNoRows {
		impl.logger.Errorw("error in getting group mappings", "error", err, "ids", resourceGroupIds)
		return nil, err
	}

	resourceIdsMap := make(map[int][]int)
	for _, resourceGroupMapping := range resourceGroupMappings {
		resourceIdsMap[resourceGroupMapping.ResourceGroupId] = append(resourceIdsMap[resourceGroupMapping.ResourceGroupId], resourceGroupMapping.ResourceId)
	}

	for _, resourceGroup := range resourceGroups {
		resourceIDs := resourceIdsMap[resourceGroup.Id]
		var criteria *FilterCriteria
		if resourceGroup.FilterCriteria != "" {
			// Dynamic group: resolve its criteria to the currently-matching app IDs *before*
			// the len(resourceIDs) > 0 check below, instead of relying on
			// resource_group_mapping (which a dynamic group never has rows in).
			parsedCriteria, err := unmarshalFilterCriteria(resourceGroup.FilterCriteria)
			if err != nil {
				impl.logger.Errorw("error in unmarshalling filter criteria", "error", err, "resourceGroupId", resourceGroup.Id)
				return nil, err
			}
			resolvedIds, err := impl.resolveFilterCriteriaToResourceIds(parsedCriteria, resourceGroup.ResourceId)
			if err != nil {
				impl.logger.Errorw("error in resolving filter criteria", "error", err, "resourceGroupId", resourceGroup.Id)
				return nil, err
			}
			criteria = parsedCriteria
			resourceIDs = resolvedIds
		}
		if len(resourceIDs) > 0 {
			resourceGroupDto := &ResourceGroupDto{
				Id:               resourceGroup.Id,
				Name:             resourceGroup.Name,
				Description:      resourceGroup.Description,
				ResourceIds:      resourceIDs,
				GroupType:        groupType,
				ParentResourceId: resourceGroup.ResourceId,
				FilterCriteria:   criteria,
			}
			//backward compatibility
			if groupType == APP_GROUP {
				resourceGroupDto.AppIds = resourceIDs
				resourceGroupDto.EnvironmentId = parentResourceId
			}

			resourceGroupDtos = append(resourceGroupDtos, resourceGroupDto)
		}
	}
	return resourceGroupDtos, nil
}

//func (impl *ResourceGroupServiceImpl) GetApplicationsForResourceGroup(appGroupId int) ([]*ApplicationDto, error) {
//	applications := make([]*ApplicationDto, 0)
//	appGroups, err := impl.resourceGroupMappingRepository.FindByResourceGroupId(appGroupId)
//	if err != nil && err != pg.ErrNoRows {
//		impl.logger.Errorw("error in update app group", "error", err)
//		return nil, err
//	}
//	for _, appGroup := range appGroups {
//		appGroupDto := &ApplicationDto{
//			AppId:       appGroup.ResourceId,
//			GenericNote: appGroup.ResourceGroup.GenericNote,
//		}
//		applications = append(applications, appGroupDto)
//	}
//	return applications, nil
//}

func (impl *ResourceGroupServiceImpl) GetResourceIdsByResourceGroupId(resourceGroupId int) ([]int, error) {
	resourceIds := make([]int, 0)
	resourceGroups, err := impl.resourceGroupMappingRepository.FindByResourceGroupId(resourceGroupId)
	if err != nil && err != pg.ErrNoRows {
		impl.logger.Errorw("error in getting resource groups", "error", err, "id", resourceGroupId)
		return nil, err
	}
	for _, resourceGroup := range resourceGroups {
		resourceIds = append(resourceIds, resourceGroup.ResourceId)
	}
	return resourceIds, nil
}

func (impl *ResourceGroupServiceImpl) DeleteResourceGroup(resourceGroupId int, groupType ResourceGroupType, token string, checkAuthBatch func(token string, appObject []string, action string) map[string]bool) (bool, error) {
	dbConnection := impl.resourceGroupRepository.GetConnection()
	tx, err := dbConnection.Begin()
	if err != nil {
		return false, err
	}
	// Rollback tx on error.
	defer tx.Rollback()

	resourceIdsForAuthorization := make(map[int]int)
	mappings, err := impl.resourceGroupMappingRepository.FindByResourceGroupId(resourceGroupId)
	if err != nil && err != pg.ErrNoRows {
		impl.logger.Errorw("error in fetch group mappings", "error", err, "id", resourceGroupId)
		return false, err
	}

	savedResourceGroup, err := impl.resourceGroupRepository.FindById(resourceGroupId)
	if err != nil {
		impl.logger.Errorw("error in getting resource group", "error", err, "id", resourceGroupId)
		return false, err
	}

	for _, mapping := range mappings {
		resourceIdsForAuthorization[mapping.ResourceId] = mapping.ResourceId
	}
	unauthorizedResources, err := impl.checkAuthForResources(resourceIdsForAuthorization, token, checkAuthBatch, casbin.ActionDelete, groupType, savedResourceGroup.ResourceId)
	if err != nil {
		return false, err
	}
	if len(unauthorizedResources) > 0 {
		userMessage := make(map[string]interface{})
		userMessage["message"] = "unauthorized for few requested resources"
		userMessage["unauthorizedApps"] = unauthorizedResources
		userMessage["unauthorizedResources"] = unauthorizedResources
		err = &util.ApiError{Code: "403", HttpStatusCode: 403, UserMessage: userMessage}
		return false, err
	}

	savedResourceGroup.Active = false
	savedResourceGroup.UpdatedOn = time.Now()
	savedResourceGroup.UpdatedBy = 1
	err = impl.resourceGroupRepository.Update(savedResourceGroup, tx)
	if err != nil {
		return false, err
	}

	err = tx.Commit()
	if err != nil {
		return false, err
	}
	return true, nil
}

func (impl *ResourceGroupServiceImpl) checkAuthForResources(resourceIdsForAuthorization map[int]int, token string,
	checkAuthBatch func(token string, appObject []string, action string) map[string]bool, action string, groupType ResourceGroupType, parentResourceId int) ([]string, error) {
	//authorization block starts here
	unauthorizedResources := make([]string, 0)
	var rbacObjectArr []string
	var resourceIds []int
	for resourceId, _ := range resourceIdsForAuthorization {
		resourceIds = append(resourceIds, resourceId)
	}

	var objects map[int]string
	var envObjectToName map[string]string

	if groupType == APP_GROUP {
		objects = impl.enforcerUtil.GetRbacObjectsByAppIds(resourceIds)
	} else if groupType == ENV_GROUP {
		objects, envObjectToName = impl.enforcerUtil.GetRbacObjectsByEnvIdsAndAppId(resourceIds, parentResourceId)
	}

	for _, object := range objects {
		rbacObjectArr = append(rbacObjectArr, object)
	}

	results := checkAuthBatch(token, rbacObjectArr, action)
	for _, resourceId := range resourceIds {
		resourceObject := objects[resourceId]
		if val, ok := results[resourceObject]; ok && !val {
			//if user unauthorized
			unauthorizedResources = append(unauthorizedResources, groupType.getResourceFromRbacObject(resourceObject, envObjectToName))
		}
	}
	//authorization block ends here
	return unauthorizedResources, nil
}

// resolveFilterCriteriaToResourceIds resolves a dynamic group's filter criteria to the app IDs
// that currently match, within the env the group belongs to (envId -- app-group's
// ParentResourceId). Reuses the exact same query path Application Groups' Overview tab filter
// uses, so "what the filter shows" and "what's in this group" never drift apart.
func (impl *ResourceGroupServiceImpl) resolveFilterCriteriaToResourceIds(criteria *FilterCriteria, envId int) ([]int, error) {
	appListingFilter := helper.AppListingFilter{
		Environments: []int{envId},
		AppStatuses:  criteria.AppStatuses,
		Teams:        criteria.Teams,
	}
	if criteria.TagFilters != nil {
		appListingFilter.TagFilters = &criteria.TagFilters
	}
	envContainers, err := impl.appListingRepository.FetchAppsEnvContainersWithFilter(appListingFilter)
	if err != nil {
		impl.logger.Errorw("error in resolving filter criteria to app ids", "error", err, "envId", envId)
		return nil, err
	}
	resourceIds := make([]int, 0, len(envContainers))
	for _, envContainer := range envContainers {
		resourceIds = append(resourceIds, envContainer.AppId)
	}
	return resourceIds, nil
}

func unmarshalFilterCriteria(raw string) (*FilterCriteria, error) {
	criteria := &FilterCriteria{}
	if err := json.Unmarshal([]byte(raw), criteria); err != nil {
		return nil, err
	}
	return criteria, nil
}

func (impl *ResourceGroupServiceImpl) checkAuthForResourceGroup(request *ResourceGroupDto, action string, token string) error {
	resourceIds := request.ResourceIds
	if request.FilterCriteria != nil {
		resolvedIds, err := impl.resolveFilterCriteriaToResourceIds(request.FilterCriteria, request.ParentResourceId)
		if err != nil {
			return err
		}
		resourceIds = resolvedIds
	}
	resourceIdsForAuthorization := make(map[int]int)
	for _, resourceId := range resourceIds {
		resourceIdsForAuthorization[resourceId] = resourceId
	}
	unauthorizedResources, err := impl.checkAuthForResources(resourceIdsForAuthorization, token, request.CheckAuthBatch, action, request.GroupType, request.ParentResourceId)
	if err != nil {
		return err
	}
	if len(unauthorizedResources) > 0 {
		userMessage := make(map[string]interface{})
		userMessage["message"] = "unauthorized for few requested apps"
		userMessage["unauthorizedApps"] = unauthorizedResources
		userMessage["unauthorizedResources"] = unauthorizedResources
		err = &util.ApiError{Code: "403", HttpStatusCode: 403, UserMessage: userMessage}
		return err
	}
	return nil
}

func (impl *ResourceGroupServiceImpl) CheckResourceGroupPermissions(request *ResourceGroupDto, token string) (bool, error) {
	err := impl.checkAuthForResourceGroup(request, casbin.ActionCreate, token)
	if err != nil {
		return false, err
	}
	return true, nil
}
