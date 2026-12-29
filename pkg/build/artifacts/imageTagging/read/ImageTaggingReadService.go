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

package read

import (
	"errors"
	"strings"

	bean "github.com/devtron-labs/devtron/api/bean"
	"github.com/caarlos0/env"
	repository "github.com/devtron-labs/devtron/internal/sql/repository/imageTagging"
	"github.com/go-pg/pg"
	"go.uber.org/zap"
)

type ImageTaggingReadService interface {
	// GetImageTaggingServiceConfig returns the ImageTaggingServiceConfig
	GetImageTaggingServiceConfig() *ImageTaggingServiceConfig
	// GetTagNamesByArtifactId gets all the tag names for the given artifactId
	GetTagNamesByArtifactId(artifactId int) ([]string, error)
	// GetUniqueTagsByAppId gets all the unique tag names for the given appId
	GetUniqueTagsByAppId(appId int) ([]string, error)
	// ResolveReleaseOrImageTagMatch decides whether a typed search value should match
	// as a release tag (exact, if an active - non-deleted - release tag with this name
	// exists for the app) or fall back to an image tag match. Never both; release tags
	// already guarantee at most one artifact per app via the (app_id, tag_name) unique
	// index, so this is decided once up front rather than as an OR in the query.
	ResolveReleaseOrImageTagMatch(appId int, value string) (*bean.ReleaseOrImageTagMatch, error)
	// ArtifactHasActiveReleaseTag reports whether this specific artifact carries a
	// non-deleted release tag with this exact (already-normalized) name.
	ArtifactHasActiveReleaseTag(artifactId int, appId int, tagName string) (bool, error)
}

type ImageTaggingReadServiceImpl struct {
	logger                    *zap.SugaredLogger
	imageTaggingServiceConfig *ImageTaggingServiceConfig
	imageTaggingRepo          repository.ImageTaggingRepository
}

func NewImageTaggingReadServiceImpl(
	imageTaggingRepo repository.ImageTaggingRepository,
	logger *zap.SugaredLogger) (*ImageTaggingReadServiceImpl, error) {
	imageTaggingServiceConfig := &ImageTaggingServiceConfig{}
	err := env.Parse(imageTaggingServiceConfig)
	if err != nil {
		logger.Infow("error occurred while parsing ImageTaggingServiceConfig,so setting HIDE_IMAGE_TAGGING_HARD_DELETE to default value", "err", err)
		return nil, err
	}
	return &ImageTaggingReadServiceImpl{
		logger:                    logger,
		imageTaggingServiceConfig: imageTaggingServiceConfig,
		imageTaggingRepo:          imageTaggingRepo,
	}, nil
}

func (impl *ImageTaggingReadServiceImpl) GetImageTaggingServiceConfig() *ImageTaggingServiceConfig {
	return impl.imageTaggingServiceConfig
}

func (impl *ImageTaggingReadServiceImpl) GetTagNamesByArtifactId(artifactId int) ([]string, error) {
	imageReleaseTags, err := impl.imageTaggingRepo.GetTagsByArtifactId(artifactId)
	if err != nil && !errors.Is(err, pg.ErrNoRows) {
		impl.logger.Errorw("error in fetching image tags using artifactId", "err", err, "artifactId", artifactId)
		return nil, err
	}
	imageLabels := make([]string, 0, len(imageReleaseTags))
	for _, imageTag := range imageReleaseTags {
		imageLabels = append(imageLabels, imageTag.TagName)
	}
	return imageLabels, nil
}

func (impl *ImageTaggingReadServiceImpl) GetUniqueTagsByAppId(appId int) ([]string, error) {
	imageTags, err := impl.imageTaggingRepo.GetTagsByAppId(appId)
	if err != nil {
		impl.logger.Errorw("error in fetching image tags using appId", "err", err, "appId", appId)
		return nil, err
	}
	uniqueTags := make([]string, len(imageTags))
	for i, tag := range imageTags {
		uniqueTags[i] = tag.TagName
	}
	return uniqueTags, nil
}

func (impl *ImageTaggingReadServiceImpl) ResolveReleaseOrImageTagMatch(appId int, value string) (*bean.ReleaseOrImageTagMatch, error) {
	// tags are always lowercased on save (CreateOrUpdateImageTagging) - lowercase the
	// search value too, so `V1.2` finds a tag saved as `v1.2`, without needing ILIKE.
	normalizedValue := strings.ToLower(value)
	exists, err := impl.imageTaggingRepo.ExistsActiveTagForApp(appId, normalizedValue)
	if err != nil {
		impl.logger.Errorw("error in checking for an active release tag", "err", err, "appId", appId, "value", normalizedValue)
		return nil, err
	}
	if exists {
		return &bean.ReleaseOrImageTagMatch{IsReleaseTag: true, Value: normalizedValue, OriginalValue: value}, nil
	}
	// image tags are matched as typed - case-sensitive, consistent with the existing
	// `search` param behaviour on this same endpoint.
	return &bean.ReleaseOrImageTagMatch{IsReleaseTag: false, Value: value}, nil
}

func (impl *ImageTaggingReadServiceImpl) ArtifactHasActiveReleaseTag(artifactId int, appId int, tagName string) (bool, error) {
	has, err := impl.imageTaggingRepo.ArtifactHasActiveTag(artifactId, appId, tagName)
	if err != nil {
		impl.logger.Errorw("error in checking artifact for an active release tag", "err", err, "artifactId", artifactId, "appId", appId, "tagName", tagName)
		return false, err
	}
	return has, nil
}
