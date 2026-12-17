/*
 * Copyright (c) 2020-2024. Devtron Inc.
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

package pipeline

import (
	"encoding/json"
	bean2 "github.com/devtron-labs/devtron/api/bean"
	"github.com/devtron-labs/devtron/internal/sql/repository"
	"github.com/devtron-labs/devtron/pkg/app"
	"github.com/devtron-labs/devtron/pkg/config/configDiff/bean"
	"go.uber.org/zap"
)

type DevtronAppCMCSService interface {
	//FetchConfigmapSecretsForCdStages : Delegating the request to appService for fetching cm/cs,
	// secret values are masked when userHasAdminAccess is false
	FetchConfigmapSecretsForCdStages(appId, envId int, userHasAdminAccess bool) (ConfigMapSecretsResponse, error)
}

type DevtronAppCMCSServiceImpl struct {
	logger               *zap.SugaredLogger
	appService           app.AppService
	attributesRepository repository.AttributesRepository
}

func NewDevtronAppCMCSServiceImpl(
	logger *zap.SugaredLogger,
	appService app.AppService,
	attributesRepository repository.AttributesRepository) *DevtronAppCMCSServiceImpl {

	return &DevtronAppCMCSServiceImpl{
		logger:               logger,
		appService:           appService,
		attributesRepository: attributesRepository,
	}
}

func (impl *DevtronAppCMCSServiceImpl) FetchConfigmapSecretsForCdStages(appId, envId int, userHasAdminAccess bool) (ConfigMapSecretsResponse, error) {
	configMapSecrets, err := impl.appService.GetConfigMapAndSecretJson(appId, envId)
	if err != nil {
		impl.logger.Errorw("error while fetching config secrets ", "err", err)
		return ConfigMapSecretsResponse{}, err
	}
	existingConfigMapSecrets := ConfigMapSecretsResponse{}
	err = json.Unmarshal(configMapSecrets, &existingConfigMapSecrets)
	if err != nil {
		impl.logger.Error(err)
		return ConfigMapSecretsResponse{}, err
	}
	if !userHasAdminAccess {
		impl.maskSecretValues(existingConfigMapSecrets.Secrets)
	}
	return existingConfigMapSecrets, nil
}

// maskSecretValues keeps the secret keys and replaces every value with bean.SecretMaskedValue.
// If the data cannot be parsed, it is dropped instead of being returned unmasked.
func (impl *DevtronAppCMCSServiceImpl) maskSecretValues(secrets []bean2.ConfigSecretMap) {
	for i := range secrets {
		if len(secrets[i].Data) == 0 {
			continue
		}
		secretData := make(map[string]json.RawMessage)
		err := json.Unmarshal(secrets[i].Data, &secretData)
		if err != nil {
			impl.logger.Errorw("error in unmarshalling secret data, dropping it from response", "secretName", secrets[i].Name, "err", err)
			secrets[i].Data = nil
			continue
		}
		maskedData := make(map[string]string, len(secretData))
		for key := range secretData {
			maskedData[key] = bean.SecretMaskedValue
		}
		secrets[i].Data, err = json.Marshal(maskedData)
		if err != nil {
			impl.logger.Errorw("error in marshalling masked secret data, dropping it from response", "secretName", secrets[i].Name, "err", err)
			secrets[i].Data = nil
		}
	}
}
