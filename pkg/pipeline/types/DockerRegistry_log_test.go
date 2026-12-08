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

package types

import (
	"bytes"
	"strings"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// Handlers log these configs as values, services as pointers, and an error path may log a nil
// pointer. None of them may leak credentials or panic.
func TestRegistryConfigLogOmitsSecrets(t *testing.T) {
	ips := DockerRegistryIpsConfigBean{CredentialType: "CUSTOM_CREDENTIAL", CredentialValue: "test-pull-credential"}
	registry := DockerArtifactStoreBean{
		Id:                      "my-registry",
		RegistryURL:             "https://user:test-url-password@registry.example.com",
		Password:                "test-password",
		AWSSecretAccessKey:      "test-secret-key",
		Cert:                    "test-cert",
		DockerRegistryIpsConfig: &ips,
	}
	secrets := []string{"test-pull-credential", "test-url-password", "test-password", "test-secret-key", "test-cert"}

	tests := []struct {
		name    string
		payload interface{}
		want    string // a safe field that must still be logged
	}{
		{"registry value", registry, "my-registry"},
		{"registry pointer", &registry, "my-registry"},
		{"registry nil pointer", (*DockerArtifactStoreBean)(nil), `"payload":{}`},
		{"pull config value", ips, "CUSTOM_CREDENTIAL"},
		{"pull config pointer", &ips, "CUSTOM_CREDENTIAL"},
		{"pull config nil pointer", (*DockerRegistryIpsConfigBean)(nil), `"payload":{}`},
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
