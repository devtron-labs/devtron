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

package bean

import (
	"fmt"
	"strings"
	"unicode"
)

const (
	HostUrlKey                     string = "url"
	API_SECRET_KEY                 string = "apiTokenSecret"
	ENCRYPTION_KEY                 string = "encryptionKey"
	ENFORCE_DEPLOYMENT_TYPE_CONFIG string = "enforceDeploymentTypeConfig"
	PRIORITY_DEPLOYMENT_CONDITION  string = "priorityDeploymentCondition"
	UserPreferencesResourcesKey           = "resources"
	// REPO_CREDS_MIGRATION_DONE marks that the one-time migration of legacy argocd-cm/
	// devtron-gitops-secret repo credentials into ArgoCD-native repo-creds Secrets has run.
	REPO_CREDS_MIGRATION_DONE string = "repo_creds_migration_done"
)

// InternalOnlyKeys are the internal attribute keys - cannot be read or written via API
var InternalOnlyKeys = map[string]bool{
	API_SECRET_KEY:            true,
	ENCRYPTION_KEY:            true,
	REPO_CREDS_MIGRATION_DONE: true,
}

// IsInternalOnlyKey checks if the given key is an internal-only attribute key
func IsInternalOnlyKey(key string) bool {
	return InternalOnlyKeys[strings.TrimSpace(key)]
}

// ValidateAttributeKey checks that the attribute key does not contain control characters
func ValidateAttributeKey(key string) error {
	if strings.IndexFunc(key, unicode.IsControl) >= 0 {
		return fmt.Errorf("invalid attribute key: %q", key)
	}
	return nil
}

type AttributesDto struct {
	Id     int    `json:"id"`
	Key    string `json:"key,omitempty"`
	Value  string `json:"value,omitempty"`
	Active bool   `json:"active"`
	UserId int32  `json:"-"`
}

type UserAttributesDto struct {
	EmailId string `json:"emailId"`
	Key     string `json:"key"`
	Value   string `json:"value"`
	UserId  int32  `json:"-"`
}
