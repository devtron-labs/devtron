package app

import (
	"errors"
	"testing"

	"github.com/devtron-labs/devtron/api/bean/AppView"
	"github.com/devtron-labs/devtron/internal/sql/repository"
	"github.com/devtron-labs/devtron/internal/sql/repository/helper"
	userRepo "github.com/devtron-labs/devtron/pkg/auth/user/repository"
	envRepo "github.com/devtron-labs/devtron/pkg/cluster/environment/repository"
	clusterRepo "github.com/devtron-labs/devtron/pkg/cluster/repository"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// fakeAppListingRepositoryForFilterTest embeds the interface (nil) so unused methods aren't
// needed; only the methods the tests below actually exercise are overridden.
type fakeAppListingRepositoryForFilterTest struct {
	repository.AppListingRepository
	fetchAppsEnvContainersWithFilterFn func(filter helper.AppListingFilter) ([]*AppView.AppEnvironmentContainer, error)
	fetchAppsEnvContainersFn           func(envId int, appIds []int, limit, offset int) ([]*AppView.AppEnvironmentContainer, error)
	fetchLastDeployedImageFn           func(appId, envId int) (*repository.LastDeployed, error)
}

func (f *fakeAppListingRepositoryForFilterTest) FetchAppsEnvContainersWithFilter(filter helper.AppListingFilter) ([]*AppView.AppEnvironmentContainer, error) {
	return f.fetchAppsEnvContainersWithFilterFn(filter)
}

func (f *fakeAppListingRepositoryForFilterTest) FetchAppsEnvContainers(envId int, appIds []int, limit, offset int) ([]*AppView.AppEnvironmentContainer, error) {
	return f.fetchAppsEnvContainersFn(envId, appIds, limit, offset)
}

func (f *fakeAppListingRepositoryForFilterTest) FetchLastDeployedImage(appId, envId int) (*repository.LastDeployed, error) {
	return f.fetchLastDeployedImageFn(appId, envId)
}

type fakeEnvironmentRepositoryForFilterTest struct {
	envRepo.EnvironmentRepository
	env *envRepo.Environment
}

func (f *fakeEnvironmentRepositoryForFilterTest) FindById(id int) (*envRepo.Environment, error) {
	return f.env, nil
}

type fakeUserRepositoryForFilterTest struct {
	userRepo.UserRepository
}

func (f *fakeUserRepositoryForFilterTest) GetByIdIncludeDeleted(id int32) (*userRepo.UserModel, error) {
	return &userRepo.UserModel{}, nil
}

func newTestAppListingServiceForFilterTest(appListingRepo repository.AppListingRepository, environmentRepo envRepo.EnvironmentRepository) AppListingServiceImpl {
	return AppListingServiceImpl{
		Logger:                zap.NewNop().Sugar(),
		appListingRepository:  appListingRepo,
		environmentRepository: environmentRepo,
		userRepository:        &fakeUserRepositoryForFilterTest{},
	}
}

func testEnvironment() *envRepo.Environment {
	return &envRepo.Environment{
		Id:        46,
		Name:      "automation",
		ClusterId: 1,
		Namespace: "automation",
		Cluster:   &clusterRepo.Cluster{ClusterName: "default_cluster"},
	}
}

func TestFetchOverviewAppsByEnvironmentWithFilter_MapsRequestToAppListingFilter(t *testing.T) {
	var capturedFilter helper.AppListingFilter
	fakeRepo := &fakeAppListingRepositoryForFilterTest{
		fetchAppsEnvContainersWithFilterFn: func(filter helper.AppListingFilter) ([]*AppView.AppEnvironmentContainer, error) {
			capturedFilter = filter
			return []*AppView.AppEnvironmentContainer{
				{AppId: 248, AppName: "dashboard", TeamId: 3, AppStatus: "Healthy"},
			}, nil
		},
		fetchLastDeployedImageFn: func(appId, envId int) (*repository.LastDeployed, error) {
			return nil, nil
		},
	}
	impl := newTestAppListingServiceForFilterTest(fakeRepo, &fakeEnvironmentRepositoryForFilterTest{env: testEnvironment()})

	value := "prod"
	req := AppGroupFilterRequest{
		AppStatuses: []string{"Healthy", "Degraded"},
		Teams:       []int{12, 34},
		TagFilters:  []helper.TagFilter{{Key: "env", Operator: helper.TagFilterOperatorEquals, Value: &value}},
		AppIds:      []int{82, 126, 167, 248},
	}

	resp, err := impl.FetchOverviewAppsByEnvironmentWithFilter(46, req)
	require.NoError(t, err)

	require.Equal(t, []int{46}, capturedFilter.Environments)
	require.Equal(t, req.AppStatuses, capturedFilter.AppStatuses)
	require.Equal(t, req.Teams, capturedFilter.Teams)
	require.Equal(t, req.AppIds, capturedFilter.AppIds)
	require.NotNil(t, capturedFilter.TagFilters)
	require.Equal(t, req.TagFilters, *capturedFilter.TagFilters)

	require.Equal(t, 46, resp.EnvironmentId)
	require.Equal(t, "automation", resp.EnvironmentName)
	require.Equal(t, "default_cluster", resp.ClusterName)
	require.Len(t, resp.Apps, 1)
	require.Equal(t, 248, resp.Apps[0].AppId)
}

func TestFetchOverviewAppsByEnvironmentWithFilter_NoTagFilters_LeavesFilterNil(t *testing.T) {
	var capturedFilter helper.AppListingFilter
	fakeRepo := &fakeAppListingRepositoryForFilterTest{
		fetchAppsEnvContainersWithFilterFn: func(filter helper.AppListingFilter) ([]*AppView.AppEnvironmentContainer, error) {
			capturedFilter = filter
			return []*AppView.AppEnvironmentContainer{}, nil
		},
		fetchLastDeployedImageFn: func(appId, envId int) (*repository.LastDeployed, error) {
			return nil, nil
		},
	}
	impl := newTestAppListingServiceForFilterTest(fakeRepo, &fakeEnvironmentRepositoryForFilterTest{env: testEnvironment()})

	resp, err := impl.FetchOverviewAppsByEnvironmentWithFilter(46, AppGroupFilterRequest{})
	require.NoError(t, err)
	require.Nil(t, capturedFilter.TagFilters)
	require.Empty(t, resp.Apps)
}

func TestFetchOverviewAppsByEnvironmentWithFilter_RepositoryError_Propagates(t *testing.T) {
	fakeRepo := &fakeAppListingRepositoryForFilterTest{
		fetchAppsEnvContainersWithFilterFn: func(filter helper.AppListingFilter) ([]*AppView.AppEnvironmentContainer, error) {
			return nil, errors.New("boom")
		},
	}
	impl := newTestAppListingServiceForFilterTest(fakeRepo, &fakeEnvironmentRepositoryForFilterTest{env: testEnvironment()})

	_, err := impl.FetchOverviewAppsByEnvironmentWithFilter(46, AppGroupFilterRequest{})
	require.Error(t, err)
}

// TestFetchOverviewAppsByEnvironment_StillWorksAfterRefactor is a regression test for the
// extraction of buildOverviewAppsByEnvironmentBean: the unfiltered path must behave exactly
// as it did before the filtered variant was added.
func TestFetchOverviewAppsByEnvironment_StillWorksAfterRefactor(t *testing.T) {
	fakeRepo := &fakeAppListingRepositoryForFilterTest{
		fetchAppsEnvContainersFn: func(envId int, appIds []int, limit, offset int) ([]*AppView.AppEnvironmentContainer, error) {
			return []*AppView.AppEnvironmentContainer{
				{AppId: 126, AppName: "canary-app", PipelineId: 268},
			}, nil
		},
		fetchLastDeployedImageFn: func(appId, envId int) (*repository.LastDeployed, error) {
			return nil, nil
		},
	}
	impl := newTestAppListingServiceForFilterTest(fakeRepo, &fakeEnvironmentRepositoryForFilterTest{env: testEnvironment()})

	resp, err := impl.FetchOverviewAppsByEnvironment(46, 0, 0)
	require.NoError(t, err)
	require.Equal(t, 46, resp.EnvironmentId)
	require.Len(t, resp.Apps, 1)
	require.Equal(t, 126, resp.Apps[0].AppId)
}
