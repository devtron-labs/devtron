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

// Handlers log the DTO as a value, services as a pointer, and an error path may log a nil
// pointer. None of them may leak credentials or panic.
func TestGitOpsConfigDtoLogOmitsSecrets(t *testing.T) {
	dto := GitOpsConfigDto{
		Provider:  "GITLAB",
		Token:     "test-token",
		Host:      "https://user:test-host-password@gitlab.example.com",
		TLSConfig: &bean.TLSConfig{CaData: "test-ca-data", TLSCertData: "test-tls-cert", TLSKeyData: "test-tls-key"},
	}
	secrets := []string{"test-token", "test-host-password", "test-ca-data", "test-tls-cert", "test-tls-key"}

	tests := []struct {
		name    string
		payload interface{}
		want    string // a safe field that must still be logged
	}{
		{"value", dto, "GITLAB"},
		{"pointer", &dto, "GITLAB"},
		{"nil pointer", (*GitOpsConfigDto)(nil), `"payload":{}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			core := zapcore.NewCore(zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig()), zapcore.AddSync(&out), zapcore.DebugLevel)
			zap.New(core).Sugar().Infow("request payload", "payload", tt.payload)
			line := out.String()

			for _, secret := range secrets {
				if strings.Contains(line, secret) {
					t.Errorf("log line contains %q: %s", secret, line)
				}
			}
			if !strings.Contains(line, tt.want) {
				t.Errorf("log line is missing %q: %s", tt.want, line)
			}
		})
	}
}
