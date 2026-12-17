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

package chartRepo

import (
	"encoding/json"
	"testing"

	serverEnvConfig "github.com/devtron-labs/devtron/pkg/server/config"
	batchv1 "k8s.io/api/batch/v1"
)

func TestManualAppSyncJobByteArr(t *testing.T) {
	t.Setenv("PG_PASSWORD", `p"a\ss`)
	t.Setenv("PG_SSL_MODE", "verify-full")
	t.Setenv("PG_SSL_ROOT_CERT", "/etc/postgresql/ca.crt")
	provider := &ChartProviderConfig{ChartProviderId: "1"}

	build := func(cfg *serverEnvConfig.ServerEnvConfig) (batchv1.Job, error) {
		var job batchv1.Job
		b, err := manualAppSyncJobByteArr(cfg, provider)
		if err == nil {
			err = json.Unmarshal(b, &job)
		}
		return job, err
	}
	envOf := func(job batchv1.Job) map[string]string {
		env := map[string]string{}
		for _, e := range job.Spec.Template.Spec.Containers[0].Env {
			env[e.Name] = e.Value
		}
		return env
	}

	// defaults: no volumes, SSL env passed through, special characters escaped
	job, err := build(&serverEnvConfig.ServerEnvConfig{AppSyncServiceAccount: "chart-sync"})
	if err != nil {
		t.Fatal(err)
	}
	pod := job.Spec.Template.Spec
	if len(pod.Volumes) != 0 || len(pod.Containers[0].VolumeMounts) != 0 {
		t.Fatalf("expected no volumes by default, got volumes=%v mounts=%v", pod.Volumes, pod.Containers[0].VolumeMounts)
	}
	env := envOf(job)
	if env["PG_PASSWORD"] != `p"a\ss` || env["PG_SSL_MODE"] != "verify-full" || env["PG_SSL_ROOT_CERT"] != "/etc/postgresql/ca.crt" {
		t.Fatalf("unexpected env: %v", env)
	}
	if job.Name != manualAppSyncJobName || pod.ServiceAccountName != "chart-sync" || *job.Spec.BackoffLimit != 4 {
		t.Fatalf("job defaults changed: %+v", job)
	}

	// CA Secret projected read-only at the cert directory
	job, err = build(&serverEnvConfig.ServerEnvConfig{
		AppSyncJobVolumes:      `[{"name":"pg-ca","secret":{"secretName":"postgresql-root-ca"}}]`,
		AppSyncJobVolumeMounts: `[{"name":"pg-ca","mountPath":"/etc/postgresql","readOnly":true}]`,
	})
	if err != nil {
		t.Fatal(err)
	}
	pod = job.Spec.Template.Spec
	if len(pod.Volumes) != 1 || pod.Volumes[0].Secret == nil || pod.Volumes[0].Secret.SecretName != "postgresql-root-ca" {
		t.Fatalf("volume not added: %v", pod.Volumes)
	}
	if m := pod.Containers[0].VolumeMounts; len(m) != 1 || m[0].MountPath != "/etc/postgresql" || !m[0].ReadOnly {
		t.Fatalf("mount not added: %v", m)
	}

	// YAML-style resources (accepted by the old template) still parse
	job, err = build(&serverEnvConfig.ServerEnvConfig{AppSyncJobResourcesObj: `{limits: {cpu: 500m, memory: 1Gi}}`})
	if err != nil {
		t.Fatal(err)
	}
	if l := job.Spec.Template.Spec.Containers[0].Resources.Limits; l.Cpu().String() != "500m" || l.Memory().String() != "1Gi" {
		t.Fatalf("yaml resources not parsed: %v", l)
	}

	// invalid config is rejected (caller returns before deleting the existing Job)
	for name, cfg := range map[string]*serverEnvConfig.ServerEnvConfig{
		"unmatched mount": {AppSyncJobVolumeMounts: `[{"name":"nope","mountPath":"/x"}]`},
		"malformed json":  {AppSyncJobVolumes: `[{"name":`},
		"unknown field":   {AppSyncJobVolumes: `[{"name":"a","secrt":{}}]`},
		"bad resources":   {AppSyncJobResourcesObj: `"cpu"`},
	} {
		if _, err := build(cfg); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}
