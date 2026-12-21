package application

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	helmBean "github.com/devtron-labs/devtron/api/helm-app/service/bean"
	"github.com/devtron-labs/devtron/internal/util"
	"github.com/devtron-labs/devtron/pkg/auth/authorisation/casbin"
	"github.com/devtron-labs/devtron/pkg/auth/user"
	envBean "github.com/devtron-labs/devtron/pkg/cluster/environment/bean"
	application2 "github.com/devtron-labs/devtron/pkg/k8s/application"
	appBean "github.com/devtron-labs/devtron/pkg/k8s/application/bean"
	k8sBean "github.com/devtron-labs/devtron/pkg/k8s/bean"
	"github.com/devtron-labs/devtron/pkg/terminal"
	util2 "github.com/devtron-labs/devtron/util"
	"github.com/devtron-labs/devtron/util/rbac"
	"gopkg.in/go-playground/validator.v9"
)

type ephUserService struct{ user.UserService }

func (ephUserService) GetLoggedInUser(r *http.Request) (int32, error) { return 2, nil }

type ephEnforcer struct {
	casbin.Enforcer
	allow bool
}

func (e ephEnforcer) Enforce(token string, resource string, action string, resourceItem string) bool {
	return e.allow
}

type ephEnforcerUtil struct{ rbac.EnforcerUtil }

func (ephEnforcerUtil) GetTeamEnvRBACNameByAppId(appId int, envId int) string { return "team/env/app" }
func (ephEnforcerUtil) GetEnvRBACNameByAppId(appId int, envId int) string     { return "env/app" }
func (ephEnforcerUtil) GetAppRBACNameByAppId(appId int) string                { return "team/app" }

type ephEnforcerUtilHelm struct{ rbac.EnforcerUtilHelm }

func (ephEnforcerUtilHelm) GetHelmObjectByClusterIdNamespaceAndAppName(clusterId int, namespace string, appName string) (string, string) {
	return "helm-obj", "helm-obj-2"
}

type ephK8sAppService struct {
	application2.K8sApplicationService
	resourceRequest *k8sBean.ResourceRequestBean
	validateErr     error
	createCalls     int
	terminateCalls  int
}

func (s *ephK8sAppService) ValidateTerminalRequestQuery(r *http.Request) (*terminal.TerminalSessionRequest, *k8sBean.ResourceRequestBean, error) {
	return &terminal.TerminalSessionRequest{}, s.resourceRequest, s.validateErr
}

func (s *ephK8sAppService) CreatePodEphemeralContainers(req *envBean.EphemeralContainerRequest) error {
	s.createCalls++
	return nil
}

func (s *ephK8sAppService) TerminatePodEphemeralContainer(req envBean.EphemeralContainerRequest) (bool, error) {
	s.terminateCalls++
	return true, nil
}

func newEphemeralTestHandler(allow bool, svc *ephK8sAppService) *K8sApplicationRestHandlerImpl {
	logger, _ := util.NewSugardLogger()
	return &K8sApplicationRestHandlerImpl{
		logger:                logger,
		k8sApplicationService: svc,
		enforcer:              ephEnforcer{allow: allow},
		validator:             validator.New(),
		enforcerUtil:          ephEnforcerUtil{},
		enforcerUtilHelm:      ephEnforcerUtilHelm{},
		userService:           ephUserService{},
		terminalEnvVariables:  &util2.TerminalEnvVariables{},
	}
}

func ephemeralRequestBody(t *testing.T) []byte {
	body, err := json.Marshal(envBean.EphemeralContainerRequest{
		BasicData: &envBean.EphemeralContainerBasicData{ContainerName: "debugger", Image: "busybox"},
		Namespace: "ns",
		ClusterId: 1,
		PodName:   "pod-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestEphemeralContainerHandlersStopWhenRequestIsRejected(t *testing.T) {
	helmApp := func() *k8sBean.ResourceRequestBean {
		return &k8sBean.ResourceRequestBean{ClusterId: 1, AppIdentifier: &helmBean.AppIdentifier{ClusterId: 1, Namespace: "ns", ReleaseName: "rel"}}
	}
	devtronApp := func() *k8sBean.ResourceRequestBean {
		return &k8sBean.ResourceRequestBean{ClusterId: 1, DevtronAppIdentifier: &appBean.DevtronAppIdentifier{ClusterId: 1, AppId: 1, EnvId: 1}}
	}
	cases := []struct {
		name        string
		allow       bool
		request     func() *k8sBean.ResourceRequestBean
		validateErr error
		wantStatus  int
		wantCalls   int
	}{
		{name: "helm app, no access", allow: false, request: helmApp, wantStatus: http.StatusForbidden, wantCalls: 0},
		{name: "devtron app, no access", allow: false, request: devtronApp, wantStatus: http.StatusForbidden, wantCalls: 0},
		{name: "invalid terminal query", allow: true, request: helmApp, validateErr: errors.New("bad query"), wantStatus: http.StatusBadRequest, wantCalls: 0},
		{name: "helm app, access", allow: true, request: helmApp, wantStatus: http.StatusOK, wantCalls: 1},
		{name: "devtron app, access", allow: true, request: devtronApp, wantStatus: http.StatusOK, wantCalls: 1},
	}
	for _, tc := range cases {
		for _, method := range []string{http.MethodPost, http.MethodDelete} {
			t.Run(tc.name+" "+method, func(t *testing.T) {
				svc := &ephK8sAppService{resourceRequest: tc.request(), validateErr: tc.validateErr}
				handler := newEphemeralTestHandler(tc.allow, svc)
				req := httptest.NewRequest(method, "/orchestrator/k8s/resources/ephemeralContainers?identifier=x", bytes.NewReader(ephemeralRequestBody(t)))
				req.Header.Set("token", "test-token")
				w := httptest.NewRecorder()
				calls := &svc.createCalls
				if method == http.MethodPost {
					handler.CreateEphemeralContainer(w, req)
				} else {
					handler.DeleteEphemeralContainer(w, req)
					calls = &svc.terminateCalls
				}
				if w.Code != tc.wantStatus {
					t.Fatalf("status = %d, want %d, body %s", w.Code, tc.wantStatus, w.Body.String())
				}
				if *calls != tc.wantCalls {
					t.Fatalf("service calls = %d, want %d", *calls, tc.wantCalls)
				}
			})
		}
	}
}
