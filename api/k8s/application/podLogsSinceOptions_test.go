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

package application

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	k8s2 "github.com/devtron-labs/common-lib/utils/k8s"
	"github.com/devtron-labs/devtron/api/connector"
	"github.com/devtron-labs/devtron/pkg/k8s"
	application2 "github.com/devtron-labs/devtron/pkg/k8s/application"
	bean3 "github.com/devtron-labs/devtron/pkg/k8s/bean"
	"github.com/gorilla/mux"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
	"k8s.io/client-go/rest"
)

type podLogsCommonServiceStub struct {
	k8s.K8sCommonService
	restConfig *rest.Config
}

func (s podLogsCommonServiceStub) GetRestConfigOfCluster(context.Context, *bean3.ResourceRequestBean) (*rest.Config, error) {
	return s.restConfig, nil
}

// podLogsServiceStub is the real service, except that every cluster request is allowed
type podLogsServiceStub struct {
	application2.K8sApplicationService
}

func (s podLogsServiceStub) ValidateClusterResourceRequest(context.Context, *bean3.ResourceRequestBean, func(string, k8s2.ResourceIdentifier) bool) (bool, error) {
	return true, nil
}

type podLogsPumpStub struct {
	connector.Pump
	err error
}

func (s *podLogsPumpStub) StartK8sStreamWithHeartBeat(_ context.Context, _ http.ResponseWriter, _ bool, stream io.ReadCloser, err error) {
	s.err = err
	if stream != nil {
		stream.Close()
	}
}

func TestGetPodLogsSendsOnlyOneSinceOption(t *testing.T) {
	var sent url.Values
	kubeApi := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent = r.URL.Query()
	}))
	defer kubeApi.Close()

	logger := zap.NewNop().Sugar()
	k8sUtil, err := k8s2.NewK8sUtil(logger, &k8s2.RuntimeConfig{})
	assert.NoError(t, err)
	service, err := application2.NewK8sApplicationServiceImpl(logger, nil, nil, nil, k8sUtil, nil, nil,
		podLogsCommonServiceStub{restConfig: &rest.Config{Host: kubeApi.URL}}, nil, nil, nil, nil, nil)
	assert.NoError(t, err)
	pump := &podLogsPumpStub{}
	handler := &K8sApplicationRestHandlerImpl{logger: logger, k8sApplicationService: podLogsServiceStub{service}, pump: pump}

	tests := []struct {
		name          string
		query         string
		lastEventId   string // sent by the browser when it reconnects, in nanoseconds
		wantSeconds   bool
		wantSinceTime bool
	}{
		{name: "sinceSeconds", query: "sinceSeconds=300", wantSeconds: true},
		{name: "sinceTime", query: "sinceTime=1797843000", wantSinceTime: true},
		{name: "neither", query: "tailLines=500"},
		{name: "reconnect with sinceSeconds in the url", query: "sinceSeconds=300", lastEventId: "1797843460000000000", wantSinceTime: true},
		{name: "both in the url", query: "sinceSeconds=300&sinceTime=1797843000", wantSinceTime: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sent = nil
			r := httptest.NewRequest(http.MethodGet, "/pods/logs/my-pod?namespace=default&containerName=app&clusterId=1&follow=true&"+tt.query, nil)
			r = mux.SetURLVars(r, map[string]string{"podName": "my-pod"})
			if tt.lastEventId != "" {
				r.Header.Set("Last-Event-ID", tt.lastEventId)
			}

			w := httptest.NewRecorder()
			handler.GetPodLogs(w, r)

			assert.NoError(t, pump.err)
			if !assert.NotNil(t, sent, "no request reached the kubernetes api: %s", w.Body) {
				return
			}
			assert.Equal(t, tt.wantSeconds, sent.Has("sinceSeconds"), "sinceSeconds in %s", sent)
			assert.Equal(t, tt.wantSinceTime, sent.Has("sinceTime"), "sinceTime in %s", sent)
		})
	}
}
