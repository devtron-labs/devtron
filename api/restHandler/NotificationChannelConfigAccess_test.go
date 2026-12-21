package restHandler

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/devtron-labs/devtron/internal/util"
	"github.com/devtron-labs/devtron/pkg/auth/authorisation/casbin"
	"github.com/devtron-labs/devtron/pkg/auth/user"
	"github.com/devtron-labs/devtron/pkg/notifier"
	"github.com/devtron-labs/devtron/pkg/notifier/beans"
	"github.com/gorilla/mux"
)

type notifTestUserService struct{ user.UserService }

func (s *notifTestUserService) GetLoggedInUser(r *http.Request) (int32, error) { return 42, nil }

type notifTestEnforcer struct {
	casbin.Enforcer
	allow bool
	calls int
}

func (e *notifTestEnforcer) Enforce(token string, resource string, action string, resourceItem string) bool {
	e.calls++
	return e.allow && resource == casbin.ResourceNotification && action == casbin.ActionGet && resourceItem == "*"
}

type notifTestSlackService struct {
	notifier.SlackNotificationService
	calls int
}

func (s *notifTestSlackService) FetchSlackNotificationConfigById(id int) (*beans.SlackConfigDto, error) {
	s.calls++
	return &beans.SlackConfigDto{}, nil
}

type notifTestWebhookService struct {
	notifier.WebhookNotificationService
	calls int
}

func (s *notifTestWebhookService) FetchWebhookNotificationConfigById(id int) (*beans.WebhookConfigDto, error) {
	s.calls++
	return &beans.WebhookConfigDto{}, nil
}

type notifTestSESService struct {
	notifier.SESNotificationService
	calls int
}

func (s *notifTestSESService) FetchSESNotificationConfigById(id int) (*beans.SESConfigDto, error) {
	s.calls++
	return &beans.SESConfigDto{}, nil
}

type notifTestSMTPService struct {
	notifier.SMTPNotificationService
	calls int
}

func (s *notifTestSMTPService) FetchSMTPNotificationConfigById(id int) (*beans.SMTPConfigDto, error) {
	s.calls++
	return &beans.SMTPConfigDto{}, nil
}

func TestNotificationChannelConfigFetchRequiresNotificationAccess(t *testing.T) {
	logger, _ := util.NewSugardLogger()
	for _, channel := range []string{"slack", "webhook", "ses", "smtp"} {
		for _, allow := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/allow=%v", channel, allow), func(t *testing.T) {
				enforcer := &notifTestEnforcer{allow: allow}
				slack := &notifTestSlackService{}
				webhook := &notifTestWebhookService{}
				ses := &notifTestSESService{}
				smtp := &notifTestSMTPService{}
				handler := NotificationRestHandlerImpl{
					logger:          logger,
					userAuthService: &notifTestUserService{},
					enforcer:        enforcer,
					slackService:    slack,
					webhookService:  webhook,
					sesService:      ses,
					smtpService:     smtp,
				}
				router := mux.NewRouter()
				router.Path("/notification/channel/slack/{id}").HandlerFunc(handler.FindSlackConfig).Methods("GET")
				router.Path("/notification/channel/webhook/{id}").HandlerFunc(handler.FindWebhookConfig).Methods("GET")
				router.Path("/notification/channel/ses/{id}").HandlerFunc(handler.FindSESConfig).Methods("GET")
				router.Path("/notification/channel/smtp/{id}").HandlerFunc(handler.FindSMTPConfig).Methods("GET")

				req := httptest.NewRequest(http.MethodGet, "/notification/channel/"+channel+"/7", nil)
				req.Header.Set("token", "test-token")
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, req)

				serviceCalls := slack.calls + webhook.calls + ses.calls + smtp.calls
				if enforcer.calls == 0 {
					t.Fatalf("permission check was not called")
				}
				if !allow {
					if rec.Code != http.StatusForbidden {
						t.Fatalf("expected 403, got %d", rec.Code)
					}
					if serviceCalls != 0 {
						t.Fatalf("expected no config fetch, got %d", serviceCalls)
					}
					return
				}
				if rec.Code != http.StatusOK {
					t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
				}
				if serviceCalls != 1 {
					t.Fatalf("expected 1 config fetch, got %d", serviceCalls)
				}
			})
		}
	}
}
