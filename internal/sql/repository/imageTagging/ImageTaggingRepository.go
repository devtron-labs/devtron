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

package repository

import (
	"github.com/devtron-labs/devtron/pkg/sql"
	"github.com/go-pg/pg"
	"time"
)

type ImageTaggingAction int

const ActionSave ImageTaggingAction = 0

// this action is only allowed for imageComments
const ActionEdit ImageTaggingAction = 1
const ActionSoftDelete ImageTaggingAction = 2
const ActionHardDelete ImageTaggingAction = 3

type AuditType int

const TagType AuditType = 0
const CommentType AuditType = 1

type ImageTag struct {
	TableName  struct{} `sql:"release_tags" json:"-"  pg:",discard_unknown_columns"`
	Id         int      `sql:"id,pk" json:"id"`
	TagName    string   `sql:"tag_name" json:"tagName"`
	AppId      int      `sql:"app_id" json:"appId"`
	ArtifactId int      `sql:"artifact_id" json:"artifactId"`
	Deleted    bool     `sql:"deleted" json:"deleted"` //this flag is to check soft delete
}

type ImageComment struct {
	TableName  struct{} `sql:"image_comments" json:"-"  pg:",discard_unknown_columns"`
	Id         int      `sql:"id,pk" json:"id"`
	Comment    string   `sql:"comment" json:"comment"`
	ArtifactId int      `sql:"artifact_id" json:"artifactId"`
	UserId     int      `sql:"user_id" json:"-"` //currently not sending userId in json response
}

type ImageTaggingAudit struct {
	TableName  struct{}           `sql:"image_tagging_audit" json:"-"  pg:",discard_unknown_columns"`
	Id         int                `sql:"id,pk"`
	Data       string             `sql:"data"`
	DataType   AuditType          `sql:"data_type"`
	ArtifactId int                `sql:"artifact_id"`
	UpdatedOn  time.Time          `sql:"updated_on"`
	UpdatedBy  int                `sql:"updated_by"`
	Action     ImageTaggingAction `sql:"action"`
}

type ImageTaggingRepository interface {
	//transaction util funcs
	sql.TransactionWrapper
	SaveAuditLogsInBulk(tx *pg.Tx, imageTaggingAudit []*ImageTaggingAudit) error
	SaveReleaseTagsInBulk(tx *pg.Tx, imageTags []*ImageTag) error
	SaveImageComment(tx *pg.Tx, imageComment *ImageComment) error
	GetTagsByAppId(appId int) ([]*ImageTag, error)
	ExistsActiveTagForApp(appId int, tagName string) (bool, error)
	ArtifactHasActiveTag(artifactId int, appId int, tagName string) (bool, error)
	GetTagsByArtifactId(artifactId int) ([]*ImageTag, error)
	GetImageComment(artifactId int) (ImageComment, error)
	GetImageCommentsByArtifactIds(artifactIds []int) ([]*ImageComment, error)
	UpdateReleaseTagInBulk(tx *pg.Tx, imageTags []*ImageTag) error
	UpdateImageComment(tx *pg.Tx, imageComment *ImageComment) error
	DeleteReleaseTagInBulk(tx *pg.Tx, imageTags []*ImageTag) error
}

type ImageTaggingRepositoryImpl struct {
	dbConnection *pg.DB
	*sql.TransactionUtilImpl
}

func NewImageTaggingRepositoryImpl(db *pg.DB, TransactionUtilImpl *sql.TransactionUtilImpl) *ImageTaggingRepositoryImpl {
	return &ImageTaggingRepositoryImpl{
		dbConnection:        db,
		TransactionUtilImpl: TransactionUtilImpl,
	}
}

func (impl *ImageTaggingRepositoryImpl) SaveAuditLogsInBulk(tx *pg.Tx, imageTaggingAudit []*ImageTaggingAudit) error {
	err := tx.Insert(&imageTaggingAudit)
	return err
}
func (impl *ImageTaggingRepositoryImpl) SaveReleaseTagsInBulk(tx *pg.Tx, imageTags []*ImageTag) error {
	err := tx.Insert(&imageTags)
	return err
}

func (impl *ImageTaggingRepositoryImpl) SaveImageComment(tx *pg.Tx, imageComment *ImageComment) error {
	err := tx.Insert(imageComment)
	return err
}

func (impl *ImageTaggingRepositoryImpl) GetTagsByAppId(appId int) ([]*ImageTag, error) {
	res := make([]*ImageTag, 0)
	err := impl.dbConnection.Model(&res).
		Where("app_id=?", appId).
		Select()
	return res, err
}

// ExistsActiveTagForApp reports whether a non-deleted release tag with this exact
// name exists for the app. Used to decide, before building the artifact listing
// query, whether a typed search value should match as a release tag (exact) or
// fall back to an image tag match - never both, since release tags already
// guarantee at most one artifact per app via the (app_id, tag_name) unique index.
func (impl *ImageTaggingRepositoryImpl) ExistsActiveTagForApp(appId int, tagName string) (bool, error) {
	// "deleted" is a nullable bool with no DB default, and go-pg omits false-valued
	// fields on insert, so every actively-tagged row has deleted = NULL, not false.
	// "deleted = false" would never match them - IS NOT TRUE treats NULL as active too.
	count, err := impl.dbConnection.Model((*ImageTag)(nil)).
		Where("app_id = ?", appId).
		Where("tag_name = ?", tagName).
		Where("deleted IS NOT TRUE").
		Count()
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// ArtifactHasActiveTag reports whether this specific artifact carries a non-deleted
// release tag with this exact name. Used for the currently-deployed artifact, which is
// appended to listing results in Go rather than matched via the SQL query.
func (impl *ImageTaggingRepositoryImpl) ArtifactHasActiveTag(artifactId int, appId int, tagName string) (bool, error) {
	count, err := impl.dbConnection.Model((*ImageTag)(nil)).
		Where("artifact_id = ?", artifactId).
		Where("app_id = ?", appId).
		Where("tag_name = ?", tagName).
		Where("deleted IS NOT TRUE").
		Count()
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (impl *ImageTaggingRepositoryImpl) GetTagsByArtifactId(artifactId int) ([]*ImageTag, error) {
	res := make([]*ImageTag, 0)
	err := impl.dbConnection.Model(&res).
		Where("artifact_id=?", artifactId).
		Select()
	return res, err
}

func (impl *ImageTaggingRepositoryImpl) GetImageComment(artifactId int) (ImageComment, error) {
	res := ImageComment{}
	err := impl.dbConnection.Model(&res).
		Where("artifact_id=?", artifactId).
		Select()
	return res, err
}

func (impl *ImageTaggingRepositoryImpl) GetImageCommentsByArtifactIds(artifactIds []int) ([]*ImageComment, error) {
	res := make([]*ImageComment, 0)
	if len(artifactIds) == 0 {
		return res, nil
	}
	err := impl.dbConnection.Model(&res).
		Where("artifact_id IN (?)", pg.In(artifactIds)).
		Select()
	return res, err
}

// this will update the provided release tag
func (impl *ImageTaggingRepositoryImpl) UpdateReleaseTagInBulk(tx *pg.Tx, imageTags []*ImageTag) error {
	//currently tags are not editable, can only be soft deleted or hard delete
	for _, imageTag := range imageTags {
		err := tx.Update(imageTag)
		if err != nil {
			return err
		}
	}
	return nil
}
func (impl *ImageTaggingRepositoryImpl) UpdateImageComment(tx *pg.Tx, imageComment *ImageComment) error {
	err := tx.Update(imageComment)
	return err
}

func (impl *ImageTaggingRepositoryImpl) DeleteReleaseTagInBulk(tx *pg.Tx, imageTags []*ImageTag) error {
	for _, imageTag := range imageTags {
		err := tx.Delete(imageTag)
		if err != nil {
			return err
		}
	}
	return nil
}
