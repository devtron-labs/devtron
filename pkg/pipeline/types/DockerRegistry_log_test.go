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

// Handlers log these configs as values and services log them as pointers; neither may leak credentials.
func TestRegistryConfigLogOmitsSecrets(t *testing.T) {
	ips := DockerRegistryIpsConfigBean{Active: true, CredentialValue: "test-pull-credential"}
	registry := DockerArtifactStoreBean{
		Active:                  true,
		RegistryURL:             "https://user:test-url-password@registry.example.com",
		Password:                "test-password",
		AWSSecretAccessKey:      "test-secret-key",
		Cert:                    "test-cert",
		DockerRegistryIpsConfig: &ips,
	}
	secrets := []string{"test-pull-credential", "test-url-password", "test-password", "test-secret-key", "test-cert"}

	for _, payload := range []interface{}{registry, &registry, ips, &ips} {
		var out bytes.Buffer
		core := zapcore.NewCore(zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig()), zapcore.AddSync(&out), zapcore.DebugLevel)
		zap.New(core).Sugar().Infow("request payload", "payload", payload)
		line := out.String()

		for _, secret := range secrets {
			if strings.Contains(line, secret) {
				t.Errorf("%T: log line contains %q: %s", payload, secret, line)
			}
		}
		if !strings.Contains(line, `"active":true`) {
			t.Errorf("%T: log line is missing the safe fields: %s", payload, line)
		}
	}
}
