package resourceGroup

import (
	"errors"
	"testing"

	"github.com/devtron-labs/devtron/api/bean/AppView"
	"github.com/devtron-labs/devtron/internal/sql/repository"
	"github.com/devtron-labs/devtron/internal/sql/repository/helper"
	resourceGroupRepo "github.com/devtron-labs/devtron/internal/sql/repository/resourceGroup"
	"github.com/devtron-labs/devtron/pkg/devtronResource/bean"
	"github.com/devtron-labs/devtron/pkg/devtronResource/read"
	"github.com/devtron-labs/devtron/util/rbac"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// ---- fakes ----

type fakeAppListingRepoForRGTest struct {
	repository.AppListingRepository
	fetchFn func(filter helper.AppListingFilter) ([]*AppView.AppEnvironmentContainer, error)
}

func (f *fakeAppListingRepoForRGTest) FetchAppsEnvContainersWithFilter(filter helper.AppListingFilter) ([]*AppView.AppEnvironmentContainer, error) {
	return f.fetchFn(filter)
}

type fakeSearchableKeyServiceForRGTest struct {
	read.DevtronResourceSearchableKeyService
}

func (f *fakeSearchableKeyServiceForRGTest) GetAllSearchableKeyNameIdMap() map[bean.DevtronResourceSearchableKeyName]int {
	return map[bean.DevtronResourceSearchableKeyName]int{
		bean.DEVTRON_RESOURCE_SEARCHABLE_KEY_APP_ID: 1,
		bean.DEVTRON_RESOURCE_SEARCHABLE_KEY_ENV_ID: 2,
	}
}

type fakeEnforcerUtilForRGTest struct {
	rbac.EnforcerUtil
}

func (f *fakeEnforcerUtilForRGTest) GetRbacObjectsByAppIds(appIds []int) map[int]string {
	result := make(map[int]string, len(appIds))
	for _, appId := range appIds {
		result[appId] = "team/app"
	}
	return result
}

type fakeResourceGroupRepoForRGTest struct {
	resourceGroupRepo.ResourceGroupRepository
	groups []*resourceGroupRepo.ResourceGroup
}

func (f *fakeResourceGroupRepoForRGTest) FindActiveListByParentResource(resourceId int, resourceKey int) ([]*resourceGroupRepo.ResourceGroup, error) {
	return f.groups, nil
}

type fakeResourceGroupMappingRepoForRGTest struct {
	resourceGroupRepo.ResourceGroupMappingRepository
	mappingsByGroupId map[int][]*resourceGroupRepo.ResourceGroupMapping
}

func (f *fakeResourceGroupMappingRepoForRGTest) FindByResourceGroupIds(resourceGroupIds []int) ([]*resourceGroupRepo.ResourceGroupMapping, error) {
	var all []*resourceGroupRepo.ResourceGroupMapping
	for _, id := range resourceGroupIds {
		all = append(all, f.mappingsByGroupId[id]...)
	}
	return all, nil
}

func newTestResourceGroupService(appListingFetchFn func(filter helper.AppListingFilter) ([]*AppView.AppEnvironmentContainer, error), groups []*resourceGroupRepo.ResourceGroup, mappingsByGroupId map[int][]*resourceGroupRepo.ResourceGroupMapping) *ResourceGroupServiceImpl {
	return &ResourceGroupServiceImpl{
		logger:                              zap.NewNop().Sugar(),
		resourceGroupRepository:             &fakeResourceGroupRepoForRGTest{groups: groups},
		resourceGroupMappingRepository:      &fakeResourceGroupMappingRepoForRGTest{mappingsByGroupId: mappingsByGroupId},
		enforcerUtil:                        &fakeEnforcerUtilForRGTest{},
		devtronResourceSearchableKeyService: &fakeSearchableKeyServiceForRGTest{},
		appListingRepository:                &fakeAppListingRepoForRGTest{fetchFn: appListingFetchFn},
	}
}

func allowAllCheckAuthBatch(token string, appObject []string, action string) map[string]bool {
	result := make(map[string]bool, len(appObject))
	for _, obj := range appObject {
		result[obj] = true
	}
	return result
}

func denyAllCheckAuthBatch(token string, appObject []string, action string) map[string]bool {
	result := make(map[string]bool, len(appObject))
	for _, obj := range appObject {
		result[obj] = false
	}
	return result
}

// ---- resolveFilterCriteriaToResourceIds / unmarshalFilterCriteria ----

func TestResolveFilterCriteriaToResourceIds_BuildsEnvScopedFilter(t *testing.T) {
	var captured helper.AppListingFilter
	svc := newTestResourceGroupService(func(filter helper.AppListingFilter) ([]*AppView.AppEnvironmentContainer, error) {
		captured = filter
		return []*AppView.AppEnvironmentContainer{{AppId: 82}, {AppId: 126}}, nil
	}, nil, nil)

	value := "prod"
	criteria := &FilterCriteria{
		AppStatuses: []string{"Healthy"},
		Teams:       []int{12},
		TagFilters:  []helper.TagFilter{{Key: "env", Operator: helper.TagFilterOperatorEquals, Value: &value}},
	}

	ids, err := svc.resolveFilterCriteriaToResourceIds(criteria, 46)
	require.NoError(t, err)
	require.Equal(t, []int{82, 126}, ids)
	require.Equal(t, []int{46}, captured.Environments)
	require.Equal(t, criteria.AppStatuses, captured.AppStatuses)
	require.Equal(t, criteria.Teams, captured.Teams)
	require.NotNil(t, captured.TagFilters)
	require.Equal(t, criteria.TagFilters, *captured.TagFilters)
}

func TestResolveFilterCriteriaToResourceIds_RepositoryError(t *testing.T) {
	svc := newTestResourceGroupService(func(filter helper.AppListingFilter) ([]*AppView.AppEnvironmentContainer, error) {
		return nil, errors.New("boom")
	}, nil, nil)

	_, err := svc.resolveFilterCriteriaToResourceIds(&FilterCriteria{}, 46)
	require.Error(t, err)
}

func TestUnmarshalFilterCriteria_RoundTrips(t *testing.T) {
	criteria, err := unmarshalFilterCriteria(`{"appStatuses":["Healthy"],"teams":[12]}`)
	require.NoError(t, err)
	require.Equal(t, []string{"Healthy"}, criteria.AppStatuses)
	require.Equal(t, []int{12}, criteria.Teams)
}

func TestUnmarshalFilterCriteria_InvalidJSON_ReturnsError(t *testing.T) {
	_, err := unmarshalFilterCriteria(`not json`)
	require.Error(t, err)
}

// ---- checkAuthForResourceGroup ----

func TestCheckAuthForResourceGroup_StaticGroup_UsesRequestResourceIds(t *testing.T) {
	svc := newTestResourceGroupService(nil, nil, nil)
	request := &ResourceGroupDto{
		ResourceIds:      []int{82, 126},
		GroupType:        APP_GROUP,
		ParentResourceId: 46,
		CheckAuthBatch:   allowAllCheckAuthBatch,
	}

	err := svc.checkAuthForResourceGroup(request, "create", "token")
	require.NoError(t, err)
}

// TestCheckAuthForResourceGroup_DynamicGroup_ResolvesCriteriaFirst is the regression test for
// the RBAC fix: for a dynamic group, request.ResourceIds is empty, so the auth check must run
// against the filter's *resolved* app IDs, not an empty set that would trivially pass.
func TestCheckAuthForResourceGroup_DynamicGroup_ResolvesCriteriaFirst(t *testing.T) {
	svc := newTestResourceGroupService(func(filter helper.AppListingFilter) ([]*AppView.AppEnvironmentContainer, error) {
		return []*AppView.AppEnvironmentContainer{{AppId: 82}, {AppId: 126}}, nil
	}, nil, nil)

	var authorizedObjects []string
	checkAuthBatch := func(token string, appObject []string, action string) map[string]bool {
		authorizedObjects = appObject
		return allowAllCheckAuthBatch(token, appObject, action)
	}
	request := &ResourceGroupDto{
		ResourceIds:      nil, // empty, as it would be for a dynamic group
		FilterCriteria:   &FilterCriteria{AppStatuses: []string{"Healthy"}},
		GroupType:        APP_GROUP,
		ParentResourceId: 46,
		CheckAuthBatch:   checkAuthBatch,
	}

	err := svc.checkAuthForResourceGroup(request, "create", "token")
	require.NoError(t, err)
	require.Len(t, authorizedObjects, 2, "auth check must run against the 2 resolved app ids, not an empty ResourceIds")
}

func TestCheckAuthForResourceGroup_DynamicGroup_RejectsWhenUnauthorized(t *testing.T) {
	svc := newTestResourceGroupService(func(filter helper.AppListingFilter) ([]*AppView.AppEnvironmentContainer, error) {
		return []*AppView.AppEnvironmentContainer{{AppId: 82}}, nil
	}, nil, nil)

	request := &ResourceGroupDto{
		FilterCriteria:   &FilterCriteria{AppStatuses: []string{"Healthy"}},
		GroupType:        APP_GROUP,
		ParentResourceId: 46,
		CheckAuthBatch:   denyAllCheckAuthBatch,
	}

	err := svc.checkAuthForResourceGroup(request, "create", "token")
	require.Error(t, err, "a user not authorized for the resolved apps must not be able to create/update a dynamic group")
}

// ---- GetActiveResourceGroupList ----

func TestGetActiveResourceGroupList_StaticGroup_Unaffected(t *testing.T) {
	groups := []*resourceGroupRepo.ResourceGroup{{Id: 1, Name: "static-group", ResourceId: 46}}
	mappings := map[int][]*resourceGroupRepo.ResourceGroupMapping{
		1: {{ResourceGroupId: 1, ResourceId: 82}, {ResourceGroupId: 1, ResourceId: 126}},
	}
	svc := newTestResourceGroupService(nil, groups, mappings)

	result, err := svc.GetActiveResourceGroupList("token", allowAllCheckAuthBatch, 46, APP_GROUP)
	require.NoError(t, err)
	require.Len(t, result, 1)
	require.ElementsMatch(t, []int{82, 126}, result[0].ResourceIds)
	require.Nil(t, result[0].FilterCriteria)
}

// TestGetActiveResourceGroupList_DynamicGroup_ResolvesCriteriaAheadOfEmptyCheck is the
// regression test for the Reads fix: a dynamic group has zero resource_group_mapping rows, so
// without resolving its criteria first it would be silently dropped by the len(resourceIDs) > 0
// check.
func TestGetActiveResourceGroupList_DynamicGroup_ResolvesCriteriaAheadOfEmptyCheck(t *testing.T) {
	criteriaJson := `{"appStatuses":["Healthy"]}`
	groups := []*resourceGroupRepo.ResourceGroup{{Id: 2, Name: "dynamic-group", ResourceId: 46, FilterCriteria: criteriaJson}}
	// No mapping rows for this group at all.
	svc := newTestResourceGroupService(func(filter helper.AppListingFilter) ([]*AppView.AppEnvironmentContainer, error) {
		return []*AppView.AppEnvironmentContainer{{AppId: 248}}, nil
	}, groups, nil)

	result, err := svc.GetActiveResourceGroupList("token", allowAllCheckAuthBatch, 46, APP_GROUP)
	require.NoError(t, err)
	require.Len(t, result, 1, "the dynamic group must still appear even with zero mapping rows")
	require.Equal(t, []int{248}, result[0].ResourceIds)
	require.NotNil(t, result[0].FilterCriteria)
	require.Equal(t, []string{"Healthy"}, result[0].FilterCriteria.AppStatuses)
}

func TestGetActiveResourceGroupList_DynamicGroup_HiddenWhenCriteriaMatchesNothing(t *testing.T) {
	criteriaJson := `{"appStatuses":["Degraded"]}`
	groups := []*resourceGroupRepo.ResourceGroup{{Id: 3, Name: "dynamic-group-empty", ResourceId: 46, FilterCriteria: criteriaJson}}
	svc := newTestResourceGroupService(func(filter helper.AppListingFilter) ([]*AppView.AppEnvironmentContainer, error) {
		return []*AppView.AppEnvironmentContainer{}, nil
	}, groups, nil)

	result, err := svc.GetActiveResourceGroupList("token", allowAllCheckAuthBatch, 46, APP_GROUP)
	require.NoError(t, err)
	require.Empty(t, result, "a dynamic group that currently matches no apps stays hidden, same as a static group with no mapped apps")
}
