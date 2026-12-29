package chartRepo

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/devtron-labs/devtron/internal/util"
	"github.com/devtron-labs/devtron/pkg/attributes"
	"github.com/devtron-labs/devtron/pkg/auth/authorisation/casbin"
	"github.com/devtron-labs/devtron/pkg/auth/user"
	"github.com/devtron-labs/devtron/pkg/chartRepo"
	"github.com/gorilla/mux"
)

type readAccessUserService struct{ user.UserService }

func (readAccessUserService) GetLoggedInUser(r *http.Request) (int32, error) { return 42, nil }

type readAccessEnforcer struct {
	casbin.Enforcer
	allow bool
	calls *int
}

func (e readAccessEnforcer) Enforce(token string, resource string, action string, resourceItem string) bool {
	*e.calls++
	return e.allow && resource == casbin.ResourceGlobal && action == casbin.ActionUpdate && resourceItem == "*"
}

type readAccessChartRepoService struct {
	chartRepo.ChartRepositoryService
	calls int
}

func (s *readAccessChartRepoService) GetChartRepoList() ([]*chartRepo.ChartRepoWithIsEditableDto, error) {
	s.calls++
	return []*chartRepo.ChartRepoWithIsEditableDto{{ChartRepoDto: chartRepo.ChartRepoDto{Id: 7, Name: "private-helm"}}}, nil
}

func (s *readAccessChartRepoService) GetChartRepoById(id int) (*chartRepo.ChartRepoDto, error) {
	s.calls++
	return &chartRepo.ChartRepoDto{Id: id, Name: "private-helm"}, nil
}

type readAccessAttributesService struct{ attributes.AttributesService }

func (readAccessAttributesService) UpdateKeyValueByOne(key string) error { return nil }

func TestChartRepoReadApisRequireGlobalUpdateAccess(t *testing.T) {
	logger, _ := util.NewSugardLogger()
	for _, allow := range []bool{false, true} {
		for _, api := range []string{"list", "byId"} {
			enforcerCalls := 0
			svc := &readAccessChartRepoService{}
			handler := &ChartRepositoryRestHandlerImpl{
				Logger:                 logger,
				chartRepositoryService: svc,
				userAuthService:        readAccessUserService{},
				enforcer:               readAccessEnforcer{allow: allow, calls: &enforcerCalls},
				attributesService:      readAccessAttributesService{},
			}
			w := httptest.NewRecorder()
			if api == "list" {
				req := httptest.NewRequest(http.MethodGet, "/orchestrator/chart-repo/list", nil)
				req.Header.Set("token", "t")
				handler.GetChartRepoList(w, req)
			} else {
				req := httptest.NewRequest(http.MethodGet, "/orchestrator/chart-repo/7", nil)
				req.Header.Set("token", "t")
				req = mux.SetURLVars(req, map[string]string{"id": "7"})
				handler.GetChartRepoById(w, req)
			}
			wantStatus, wantCalls := http.StatusForbidden, 0
			if allow {
				wantStatus, wantCalls = http.StatusOK, 1
			}
			if w.Code != wantStatus {
				t.Errorf("%s allow=%v: status = %d, want %d, body %s", api, allow, w.Code, wantStatus, w.Body.String())
			}
			if svc.calls != wantCalls {
				t.Errorf("%s allow=%v: service calls = %d, want %d", api, allow, svc.calls, wantCalls)
			}
			if enforcerCalls == 0 {
				t.Errorf("%s allow=%v: permission was not checked", api, allow)
			}
		}
	}
}
