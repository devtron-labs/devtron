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
	"fmt"
	"strconv"
	"strings"

	serverEnvConfig "github.com/devtron-labs/devtron/pkg/server/config"
	"github.com/devtron-labs/devtron/pkg/sql"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/yaml"
)

type ChartProviderConfig struct {
	ChartProviderId string
	IsOCIRegistry   bool
}

const manualAppSyncJobName = "app-manual-sync-job"

// manualAppSyncJobByteArr builds the manual chart-sync Job as a typed object so every value is JSON-escaped.
// Optional resources/volumes/volumeMounts config is validated here, before the caller replaces the existing Job.
func manualAppSyncJobByteArr(cfg *serverEnvConfig.ServerEnvConfig, chartProviderConfig *ChartProviderConfig) ([]byte, error) {
	dbCfg, err := sql.GetConfig()
	if err != nil {
		return nil, err
	}
	container := corev1.Container{
		Name:  "chart-sync",
		Image: cfg.AppSyncImage,
		Ports: []corev1.ContainerPort{{ContainerPort: 8080, Name: "metrics", Protocol: corev1.ProtocolTCP}},
		Env: []corev1.EnvVar{
			{Name: "PG_ADDR", Value: dbCfg.Addr},
			{Name: "PG_DATABASE", Value: dbCfg.Database},
			{Name: "PG_USER", Value: dbCfg.User},
			{Name: "PG_PASSWORD", Value: dbCfg.Password},
			{Name: "PG_SSL_MODE", Value: dbCfg.SslMode},
			{Name: "PG_SSL_ROOT_CERT", Value: dbCfg.SslRootCert},
			{Name: "CHART_PROVIDER_ID", Value: chartProviderConfig.ChartProviderId},
			{Name: "IS_OCI_REGISTRY", Value: strconv.FormatBool(chartProviderConfig.IsOCIRegistry)},
			{Name: "PARALLELISM_LIMIT_FOR_TAG_PROCESSING", Value: strconv.Itoa(cfg.ParallelismLimitForTagProcessing)},
			{Name: "APP_SYNC_SHUTDOWN_WAIT_DURATION", Value: strconv.Itoa(cfg.AppSyncJobShutDownWaitDuration)},
		},
	}
	// lenient YAML, as before this Job was typed: existing values like {limits: {cpu: 500m}} must keep working
	if err = yaml.Unmarshal([]byte(cfg.AppSyncJobResourcesObj), &container.Resources); err != nil {
		return nil, fmt.Errorf("invalid APP_SYNC_JOB_RESOURCES_OBJ: %w", err)
	}
	var volumes []corev1.Volume
	if err = unmarshalStrict(cfg.AppSyncJobVolumes, &volumes, "APP_SYNC_JOB_VOLUMES"); err != nil {
		return nil, err
	}
	if err = unmarshalStrict(cfg.AppSyncJobVolumeMounts, &container.VolumeMounts, "APP_SYNC_JOB_VOLUME_MOUNTS"); err != nil {
		return nil, err
	}
	volumeNames := make(map[string]bool, len(volumes))
	for _, v := range volumes {
		volumeNames[v.Name] = true
	}
	for _, m := range container.VolumeMounts {
		if !volumeNames[m.Name] {
			return nil, fmt.Errorf("invalid APP_SYNC_JOB_VOLUME_MOUNTS: mount %q has no matching volume in APP_SYNC_JOB_VOLUMES", m.Name)
		}
	}

	labels := map[string]string{"app": manualAppSyncJobName, "component": "devtron"}
	backoffLimit, activeDeadlineSeconds := int32(4), int64(15000)
	job := batchv1.Job{
		TypeMeta:   metav1.TypeMeta{APIVersion: "batch/v1", Kind: "Job"},
		ObjectMeta: metav1.ObjectMeta{Name: manualAppSyncJobName, Namespace: "devtroncd", Labels: labels},
		Spec: batchv1.JobSpec{
			BackoffLimit:          &backoffLimit,
			ActiveDeadlineSeconds: &activeDeadlineSeconds,
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: labels},
				Spec: corev1.PodSpec{
					ServiceAccountName: cfg.AppSyncServiceAccount,
					Containers:         []corev1.Container{container},
					Volumes:            volumes,
					RestartPolicy:      corev1.RestartPolicyOnFailure,
				},
			},
		},
	}
	return json.Marshal(job)
}

// unmarshalStrict decodes an optional JSON env value, rejecting unknown fields so typos don't silently drop config.
func unmarshalStrict(raw string, out any, envName string) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return fmt.Errorf("invalid %s: %w", envName, err)
	}
	return nil
}
