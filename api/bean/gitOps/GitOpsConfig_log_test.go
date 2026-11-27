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

package gitOps

import (
	"bytes"
	"strings"
	"testing"

	"github.com/devtron-labs/devtron/api/bean"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// Handlers log the DTO as a value and services log it as a pointer; neither may leak credentials.
func TestGitOpsConfigDtoLogOmitsSecrets(t *testing.T) {
	dto := GitOpsConfigDto{
		Provider:  "GITLAB",
		Token:     "test-token",
		Host:      "https://user:test-host-password@gitlab.example.com",
		TLSConfig: &bean.TLSConfig{CaData: "test-ca-data", TLSCertData: "test-tls-cert", TLSKeyData: "test-tls-key"},
	}
	secrets := []string{"test-token", "test-host-password", "test-ca-data", "test-tls-cert", "test-tls-key"}

	for _, payload := range []interface{}{dto, &dto} {
		var out bytes.Buffer
		core := zapcore.NewCore(zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig()), zapcore.AddSync(&out), zapcore.DebugLevel)
		zap.New(core).Sugar().Infow("request payload", "payload", payload)
		line := out.String()

		for _, secret := range secrets {
			if strings.Contains(line, secret) {
				t.Errorf("%T: log line contains %q: %s", payload, secret, line)
			}
		}
		if !strings.Contains(line, `"provider":"GITLAB"`) {
			t.Errorf("%T: log line is missing the safe fields: %s", payload, line)
		}
	}
}
