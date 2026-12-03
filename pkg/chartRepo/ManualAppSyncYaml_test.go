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
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
	"text/template"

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

// legacyManualAppSyncJobTemplate is the text template used to build the manual sync Job before it was replaced by a
// typed batchv1.Job, copied verbatim. It is kept only to check the new generator still produces the same Job.
const legacyManualAppSyncJobTemplate = `{"apiVersion": "batch/v1",
  "kind": "Job",
  "metadata": {
    "labels": {
       "app": "app-manual-sync-job",
       "component": "devtron"
    },
    "name": "app-manual-sync-job",
    "namespace": "devtroncd"
  },
  "spec": {
    "template": {
      "metadata": {
        "labels": {
          "app": "app-manual-sync-job",
          "component": "devtron"
        }
      },
      "spec": {
		"serviceAccount": "{{.AppSyncServiceAccount}}",
        "containers": [
          {
            "name": "chart-sync",
            "image": "{{.DockerImage}}",
 			"ports": [
              {
                "containerPort": 8080,
                "name": "metrics",
                "protocol": "TCP"
              }
            ],
			{{if .AppSyncJobResourcesObj}}
			"resources": {{.AppSyncJobResourcesObj}},
            {{end}}
            "env": [
              {
                "name": "PG_ADDR",
                "value": "{{.DbConfig.Addr}}"
              },
              {
                "name": "PG_DATABASE",
                "value": "{{.DbConfig.Database}}"
              },
              {
                "name": "PG_USER",
                "value": "{{.DbConfig.User}}"
              },
              {
                "name": "PG_PASSWORD",
                "value": "{{.DbConfig.Password}}"
              },
              {
                "name": "PG_SSL_MODE",
                "value": "{{.DbConfig.SslMode}}"
              },
              {
                "name": "PG_SSL_ROOT_CERT",
                "value": "{{.DbConfig.SslRootCert}}"
              },
			  {
                "name": "CHART_PROVIDER_ID",
                "value": "{{.ChartProviderConfig.ChartProviderId}}"
			  },
			  {
                "name": "IS_OCI_REGISTRY",
                "value": "{{.ChartProviderConfig.IsOCIRegistry}}"
			  },
              {
				"name": "PARALLELISM_LIMIT_FOR_TAG_PROCESSING",
     			"value": "{{.ParallelismLimitForTagProcessing}}"
              },
			  {
				"name": "APP_SYNC_SHUTDOWN_WAIT_DURATION",
     			"value": "{{.AppSyncJobShutDownWaitDuration}}"
              }
            ]
          }
        ],
        "restartPolicy": "OnFailure"
      }
    },
    "backoffLimit": 4,
    "activeDeadlineSeconds": 15000
  }
}`

type legacyAppSyncConfig struct {
	DbConfig struct {
		Addr, Database, User, Password, SslMode, SslRootCert string
	}
	DockerImage                      string
	AppSyncJobResourcesObj           string
	ChartProviderConfig              *ChartProviderConfig
	AppSyncServiceAccount            string
	ParallelismLimitForTagProcessing int
	AppSyncJobShutDownWaitDuration   int
}

func TestManualAppSyncJobMatchesLegacyTemplate(t *testing.T) {
	// default values; volumes/volumeMounts are not set because the legacy template has no such fields
	db := map[string]string{"PG_ADDR": "postgresql-postgresql.devtroncd", "PG_DATABASE": "orchestrator", "PG_USER": "postgres",
		"PG_PASSWORD": "password", "PG_SSL_MODE": "verify-full", "PG_SSL_ROOT_CERT": "/etc/postgresql/ca.crt"}
	for k, v := range db {
		t.Setenv(k, v)
	}
	cfg := &serverEnvConfig.ServerEnvConfig{
		AppSyncImage:                     "quay.io/devtron/chart-sync:1227622d-132-3775",
		AppSyncServiceAccount:            "chart-sync",
		AppSyncJobResourcesObj:           `{"limits":{"cpu":"1","memory":"1Gi"}}`,
		ParallelismLimitForTagProcessing: 5,
		AppSyncJobShutDownWaitDuration:   120,
	}
	provider := &ChartProviderConfig{ChartProviderId: "*", IsOCIRegistry: true}

	// render the legacy template
	data := legacyAppSyncConfig{DockerImage: cfg.AppSyncImage, AppSyncJobResourcesObj: cfg.AppSyncJobResourcesObj,
		ChartProviderConfig: provider, AppSyncServiceAccount: cfg.AppSyncServiceAccount,
		ParallelismLimitForTagProcessing: cfg.ParallelismLimitForTagProcessing, AppSyncJobShutDownWaitDuration: cfg.AppSyncJobShutDownWaitDuration}
	data.DbConfig.Addr, data.DbConfig.Database, data.DbConfig.User = db["PG_ADDR"], db["PG_DATABASE"], db["PG_USER"]
	data.DbConfig.Password, data.DbConfig.SslMode, data.DbConfig.SslRootCert = db["PG_PASSWORD"], db["PG_SSL_MODE"], db["PG_SSL_ROOT_CERT"]
	var legacy bytes.Buffer
	if err := template.Must(template.New("legacy").Parse(legacyManualAppSyncJobTemplate)).Execute(&legacy, data); err != nil {
		t.Fatal(err)
	}

	// generate with the new function
	generated, err := manualAppSyncJobByteArr(cfg, provider)
	if err != nil {
		t.Fatal(err)
	}

	pretty := func(b []byte) string {
		var out bytes.Buffer
		if err := json.Indent(&out, b, "", "  "); err != nil {
			t.Fatalf("invalid JSON: %v", err)
		}
		return out.String()
	}
	t.Logf("\n===== legacy text template =====\n%s", pretty(legacy.Bytes()))
	t.Logf("\n===== new manualAppSyncJobByteArr =====\n%s", pretty(generated))

	var legacyJob, newJob batchv1.Job
	if err := json.Unmarshal(legacy.Bytes(), &legacyJob); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(generated, &newJob); err != nil {
		t.Fatal(err)
	}
	// the legacy template set the deprecated `serviceAccount` alias; the new code sets `serviceAccountName`
	spec := &legacyJob.Spec.Template.Spec
	spec.ServiceAccountName, spec.DeprecatedServiceAccount = spec.DeprecatedServiceAccount, ""
	if !reflect.DeepEqual(legacyJob, newJob) {
		t.Fatal("new Job differs from the legacy template output")
	}
}
