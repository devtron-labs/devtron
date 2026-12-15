package appList

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/devtron-labs/devtron/api/bean/AppView"
	"github.com/devtron-labs/devtron/internal/sql/repository/helper"
	"github.com/devtron-labs/devtron/internal/util"
	"github.com/devtron-labs/devtron/pkg/app"
	"github.com/devtron-labs/devtron/pkg/auth/authorisation/casbin"
	"github.com/devtron-labs/devtron/pkg/auth/user"
	"github.com/devtron-labs/devtron/util/rbac"
	"github.com/gorilla/mux"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gopkg.in/go-playground/validator.v9"
)

// ---- fakes ----

type fakeUserServiceForGroupFilterTest struct {
	user.UserService
	userId int32
}

func (f *fakeUserServiceForGroupFilterTest) GetLoggedInUser(r *http.Request) (int32, error) {
	if f.userId == 0 {
		return 0, fmt.Errorf("no user")
	}
	return f.userId, nil
}

type fakeEnforcerForGroupFilterTest struct {
	casbin.Enforcer
	isSuperAdmin   bool
	allowedObjects map[string]bool
}

func (f *fakeEnforcerForGroupFilterTest) Enforce(token string, resource string, action string, resourceItem string) bool {
	return f.isSuperAdmin
}

func (f *fakeEnforcerForGroupFilterTest) EnforceInBatch(token string, resource string, action string, vals []string) map[string]bool {
	result := make(map[string]bool, len(vals))
	for _, v := range vals {
		result[v] = f.allowedObjects[v]
	}
	return result
}

type fakeEnforcerUtilForGroupFilterTest struct {
	rbac.EnforcerUtil
}

func (f *fakeEnforcerUtilForGroupFilterTest) GetRbacObjectsByAppIds(appIds []int) map[int]string {
	result := make(map[int]string, len(appIds))
	for _, appId := range appIds {
		result[appId] = fmt.Sprintf("team/app%d", appId)
	}
	return result
}

type fakeAppListingServiceForGroupFilterTest struct {
	app.AppListingService
	fetchOverviewAppsByEnvironmentFn           func(envId, limit, offset int) (*app.OverviewAppsByEnvironmentBean, error)
	fetchOverviewAppsByEnvironmentWithFilterFn func(envId int, req app.AppGroupFilterRequest) (*app.OverviewAppsByEnvironmentBean, error)
	validateTagFiltersErr                      error
	calledWithFilter                           *app.AppGroupFilterRequest
}

func (f *fakeAppListingServiceForGroupFilterTest) FetchOverviewAppsByEnvironment(envId, limit, offset int) (*app.OverviewAppsByEnvironmentBean, error) {
	return f.fetchOverviewAppsByEnvironmentFn(envId, limit, offset)
}

func (f *fakeAppListingServiceForGroupFilterTest) FetchOverviewAppsByEnvironmentWithFilter(envId int, req app.AppGroupFilterRequest) (*app.OverviewAppsByEnvironmentBean, error) {
	f.calledWithFilter = &req
	return f.fetchOverviewAppsByEnvironmentWithFilterFn(envId, req)
}

func (f *fakeAppListingServiceForGroupFilterTest) ValidateTagFilters(tagFilters []helper.TagFilter) error {
	return f.validateTagFiltersErr
}

func (f *fakeAppListingServiceForGroupFilterTest) NormalizeTagFilters(tagFilters []helper.TagFilter) []helper.TagFilter {
	return tagFilters
}

// ---- helpers ----

const testToken = "test-token"

func appsForTest(ids ...int) []*AppView.AppEnvironmentContainer {
	apps := make([]*AppView.AppEnvironmentContainer, 0, len(ids))
	for _, id := range ids {
		apps = append(apps, &AppView.AppEnvironmentContainer{AppId: id, AppName: fmt.Sprintf("app%d", id)})
	}
	return apps
}

func newTestAppListingHandler(t *testing.T, svc *fakeAppListingServiceForGroupFilterTest, enforcer *fakeEnforcerForGroupFilterTest) AppListingRestHandlerImpl {
	t.Helper()
	if _, err := util.InitLogger(); err != nil {
		t.Fatalf("logger init failed: %v", err)
	}
	return AppListingRestHandlerImpl{
		appListingService: svc,
		enforcer:          enforcer,
		enforcerUtil:      &fakeEnforcerUtilForGroupFilterTest{},
		userService:       &fakeUserServiceForGroupFilterTest{userId: 24},
		logger:            zap.NewNop().Sugar(),
		validator:         validator.New(),
	}
}

type overviewApiResponse struct {
	Code   int                                `json:"code"`
	Result *app.OverviewAppsByEnvironmentBean `json:"result"`
}

func doFilterRequest(t *testing.T, handler AppListingRestHandlerImpl, body string) (*httptest.ResponseRecorder, overviewApiResponse) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/orchestrator/app/list/group/46", bytes.NewBufferString(body))
	req.Header.Set("token", testToken)
	req = mux.SetURLVars(req, map[string]string{"env-id": "46"})
	rec := httptest.NewRecorder()
	handler.FetchOverviewAppsByEnvironmentWithFilter(rec, req)
	var parsed overviewApiResponse
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &parsed); err != nil {
			t.Fatalf("response is not json: %v\n%s", err, rec.Body.String())
		}
	}
	return rec, parsed
}

func doUnfilteredRequest(t *testing.T, handler AppListingRestHandlerImpl) (*httptest.ResponseRecorder, overviewApiResponse) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/orchestrator/app/list/group/46", nil)
	req.Header.Set("token", testToken)
	req = mux.SetURLVars(req, map[string]string{"env-id": "46"})
	rec := httptest.NewRecorder()
	handler.FetchOverviewAppsByEnvironment(rec, req)
	var parsed overviewApiResponse
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &parsed); err != nil {
			t.Fatalf("response is not json: %v\n%s", err, rec.Body.String())
		}
	}
	return rec, parsed
}

// ---- tests ----

func TestFetchOverviewAppsByEnvironmentWithFilter_MalformedBody_Returns400(t *testing.T) {
	svc := &fakeAppListingServiceForGroupFilterTest{}
	handler := newTestAppListingHandler(t, svc, &fakeEnforcerForGroupFilterTest{isSuperAdmin: true})

	rec, _ := doFilterRequest(t, handler, `{"appStatuses":`)

	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Nil(t, svc.calledWithFilter)
}

func TestFetchOverviewAppsByEnvironmentWithFilter_InvalidTagFilter_Returns400WithoutCallingService(t *testing.T) {
	svc := &fakeAppListingServiceForGroupFilterTest{validateTagFiltersErr: fmt.Errorf("tagFilters[0].value is required for operator EQUALS")}
	handler := newTestAppListingHandler(t, svc, &fakeEnforcerForGroupFilterTest{isSuperAdmin: true})

	rec, _ := doFilterRequest(t, handler, `{"tagFilters":[{"key":"env","operator":"EQUALS"}]}`)

	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Nil(t, svc.calledWithFilter, "service should not be called when tag filter validation fails")
}

func TestFetchOverviewAppsByEnvironmentWithFilter_DecodesRequestAndDelegatesToService(t *testing.T) {
	svc := &fakeAppListingServiceForGroupFilterTest{
		fetchOverviewAppsByEnvironmentWithFilterFn: func(envId int, req app.AppGroupFilterRequest) (*app.OverviewAppsByEnvironmentBean, error) {
			require.Equal(t, 46, envId)
			return &app.OverviewAppsByEnvironmentBean{Apps: appsForTest(82, 126)}, nil
		},
	}
	handler := newTestAppListingHandler(t, svc, &fakeEnforcerForGroupFilterTest{isSuperAdmin: true})

	rec, resp := doFilterRequest(t, handler, `{"appStatuses":["Healthy"],"teams":[12],"appIds":[82,126]}`)

	require.Equal(t, http.StatusOK, rec.Code)
	require.NotNil(t, svc.calledWithFilter)
	require.Equal(t, []string{"Healthy"}, svc.calledWithFilter.AppStatuses)
	require.Equal(t, []int{12}, svc.calledWithFilter.Teams)
	require.Equal(t, []int{82, 126}, svc.calledWithFilter.AppIds)
	require.Equal(t, 2, resp.Result.AppCount)
}

// TestFetchOverviewAppsByEnvironmentWithFilter_AppCountReflectsRbacTrim is a regression test
// for the AppCount-set-before-RBAC-trim bug: AppCount must match the apps actually returned
// to a non-admin, not the full pre-trim list.
func TestFetchOverviewAppsByEnvironmentWithFilter_AppCountReflectsRbacTrim(t *testing.T) {
	svc := &fakeAppListingServiceForGroupFilterTest{
		fetchOverviewAppsByEnvironmentWithFilterFn: func(envId int, req app.AppGroupFilterRequest) (*app.OverviewAppsByEnvironmentBean, error) {
			return &app.OverviewAppsByEnvironmentBean{Apps: appsForTest(82, 126, 167, 248)}, nil
		},
	}
	enforcer := &fakeEnforcerForGroupFilterTest{
		isSuperAdmin: false,
		allowedObjects: map[string]bool{
			"team/app82":  true,
			"team/app126": false,
			"team/app167": true,
			"team/app248": false,
		},
	}
	handler := newTestAppListingHandler(t, svc, enforcer)

	rec, resp := doFilterRequest(t, handler, `{}`)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Len(t, resp.Result.Apps, 2)
	require.Equal(t, 2, resp.Result.AppCount, "AppCount must reflect the post-RBAC-trim app list, not the full pre-trim list of 4")
}

func TestFetchOverviewAppsByEnvironment_AppCountReflectsRbacTrim(t *testing.T) {
	svc := &fakeAppListingServiceForGroupFilterTest{
		fetchOverviewAppsByEnvironmentFn: func(envId, limit, offset int) (*app.OverviewAppsByEnvironmentBean, error) {
			return &app.OverviewAppsByEnvironmentBean{Apps: appsForTest(82, 126, 167, 248)}, nil
		},
	}
	enforcer := &fakeEnforcerForGroupFilterTest{
		isSuperAdmin: false,
		allowedObjects: map[string]bool{
			"team/app82":  true,
			"team/app126": false,
			"team/app167": true,
			"team/app248": false,
		},
	}
	handler := newTestAppListingHandler(t, svc, enforcer)

	rec, resp := doUnfilteredRequest(t, handler)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Len(t, resp.Result.Apps, 2)
	require.Equal(t, 2, resp.Result.AppCount, "the existing GET handler must get the same AppCount-after-RBAC-trim fix")
}

func TestFetchOverviewAppsByEnvironmentWithFilter_SuperAdmin_SkipsRbacTrim(t *testing.T) {
	svc := &fakeAppListingServiceForGroupFilterTest{
		fetchOverviewAppsByEnvironmentWithFilterFn: func(envId int, req app.AppGroupFilterRequest) (*app.OverviewAppsByEnvironmentBean, error) {
			return &app.OverviewAppsByEnvironmentBean{Apps: appsForTest(82, 126, 167, 248)}, nil
		},
	}
	handler := newTestAppListingHandler(t, svc, &fakeEnforcerForGroupFilterTest{isSuperAdmin: true})

	rec, resp := doFilterRequest(t, handler, `{}`)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Len(t, resp.Result.Apps, 4)
	require.Equal(t, 4, resp.Result.AppCount)
}
