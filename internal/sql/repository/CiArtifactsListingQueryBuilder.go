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

package repository

import (
	"fmt"
	"strings"

	"github.com/devtron-labs/devtron/api/bean"
	"github.com/go-pg/pg"
)

const EmptyLikeRegex = "%%"

// escapeLikeMetachars escapes '\', '%', and '_' so a user-typed search value is matched
// as literal text by LIKE/ILIKE rather than as wildcards, before wrapping it with the
// unescaped '%...%' that expresses "contains".
func escapeLikeMetachars(value string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return replacer.Replace(value)
}

// buildReleaseOrImageTagMatchConditionParams returns a bind-param SQL fragment and its
// params for matching ArtifactsListFilterOptions.ReleaseOrImageTagMatch. artifactIdColumn/
// imageColumn let callers pass whatever alias the artifact table has in that query (e.g.
// "ci_artifact.id" vs "cia.id"). Returns ("", nil) if no match condition is set.
//
// Matches case-insensitively if the release tag OR the image tag (the substring after
// the LAST ':', isolated via regex rather than split_part - a registry host with a port
// e.g. host:5000/repo:tag has more than one colon, and split_part would pick the wrong
// segment) contains the value. Checked as a single OR per candidate row - contains
// matching can't guarantee at most one hit the way exact match could, so there's no
// longer a one-time decision between the two.
func buildReleaseOrImageTagMatchConditionParams(match *bean.ReleaseOrImageTagMatch, appId int, artifactIdColumn, imageColumn string) (string, []interface{}) {
	if match == nil {
		return "", nil
	}
	pattern := "%" + escapeLikeMetachars(match.Value) + "%"
	// release_tags.deleted is a nullable bool with no DB default, and go-pg omits
	// false-valued fields on insert, so an active tag's row has deleted = NULL, not
	// false. "= false" would never match it - IS NOT TRUE treats NULL as active too.
	return fmt.Sprintf(
		" AND (EXISTS (SELECT 1 FROM release_tags rt WHERE rt.artifact_id = %s AND rt.app_id = ? AND rt.deleted IS NOT TRUE AND rt.tag_name ILIKE ?) OR substring(%s from '[^:]+$') ILIKE ?)",
		artifactIdColumn, imageColumn,
	), []interface{}{appId, pattern, pattern}
}

// LinkedCiAwareOrderBy sorts newest first; a linked CI pipeline's images follow the source build they copy, not their own row id
func LinkedCiAwareOrderBy(alias string) string {
	return fmt.Sprintf("CASE WHEN %[1]s.parent_ci_artifact > 0 AND %[1]s.pipeline_id IN (SELECT id FROM ci_pipeline WHERE ci_pipeline_type = 'LINKED')"+
		" THEN %[1]s.parent_ci_artifact ELSE %[1]s.id END DESC, %[1]s.id DESC", alias)
}

func BuildQueryForParentTypeCIOrWebhook(listingFilterOpts bean.ArtifactsListFilterOptions) (string, []interface{}) {
	commonPaginatedQueryPart, commonPaginatedQueryParams := " cia.image LIKE ?", []interface{}{listingFilterOpts.SearchString}
	if cond, params := buildReleaseOrImageTagMatchConditionParams(listingFilterOpts.ReleaseOrImageTagMatch, listingFilterOpts.AppId, "cia.id", "cia.image"); cond != "" {
		commonPaginatedQueryPart += cond
		commonPaginatedQueryParams = append(commonPaginatedQueryParams, params...)
	}
	orderByClause := " ORDER BY cia.id DESC"
	limitOffsetQueryPart, limitOffsetQueryParams := " LIMIT ? OFFSET ?", []interface{}{listingFilterOpts.Limit, listingFilterOpts.Offset}
	finalQuery := ""
	var finalQueryParams []interface{}
	var remainingQueryParams []interface{}
	if listingFilterOpts.ParentStageType == bean.CI_WORKFLOW_TYPE {
		selectQuery := " SELECT cia.* "
		remainingQuery := " FROM ci_artifact cia" +
			" INNER JOIN ci_pipeline cp ON (cp.id=cia.pipeline_id or (cp.id=cia.component_id and cia.data_source='post_ci' ) )" +
			" INNER JOIN pipeline p ON (p.ci_pipeline_id = cp.id and p.id=? )" +
			" WHERE "
		remainingQueryParams = []interface{}{listingFilterOpts.PipelineId}
		if len(listingFilterOpts.ExcludeArtifactIds) > 0 {
			remainingQuery += "cia.id NOT IN (?) AND "
			remainingQueryParams = append(remainingQueryParams, pg.In(listingFilterOpts.ExcludeArtifactIds))
		}

		countQuery := " SELECT count(cia.id)  as total_count"
		totalCountQuery := countQuery + remainingQuery + commonPaginatedQueryPart
		selectQuery = fmt.Sprintf("%s,(%s) ", selectQuery, totalCountQuery)
		if listingFilterOpts.UseLinkedCiOrder {
			orderByClause = " ORDER BY " + LinkedCiAwareOrderBy("cia")
		}
		finalQuery = selectQuery + remainingQuery + commonPaginatedQueryPart + orderByClause + limitOffsetQueryPart
	} else if listingFilterOpts.ParentStageType == bean.WEBHOOK_WORKFLOW_TYPE {
		selectQuery := " SELECT cia.* "
		remainingQuery := " FROM ci_artifact cia " +
			" WHERE cia.external_ci_pipeline_id = ? AND "
		remainingQueryParams = []interface{}{listingFilterOpts.ParentId}
		if len(listingFilterOpts.ExcludeArtifactIds) > 0 {
			remainingQuery += "cia.id NOT IN (?) AND "
			remainingQueryParams = append(remainingQueryParams, pg.In(listingFilterOpts.ExcludeArtifactIds))
		}

		countQuery := " SELECT count(cia.id)  as total_count"
		totalCountQuery := countQuery + remainingQuery + commonPaginatedQueryPart
		selectQuery = fmt.Sprintf("%s,(%s) ", selectQuery, totalCountQuery)
		finalQuery = selectQuery + remainingQuery + commonPaginatedQueryPart + orderByClause + limitOffsetQueryPart
	}
	finalQueryParams = append(finalQueryParams, remainingQueryParams...)
	finalQueryParams = append(finalQueryParams, commonPaginatedQueryParams...)
	finalQueryParams = append(finalQueryParams, remainingQueryParams...)
	finalQueryParams = append(finalQueryParams, commonPaginatedQueryParams...)
	finalQueryParams = append(finalQueryParams, limitOffsetQueryParams...)
	return finalQuery, finalQueryParams
}

func BuildQueryForArtifactsForCdStage(listingFilterOptions bean.ArtifactsListFilterOptions) (string, []interface{}) {
	// expected result -> will fetch all successfully deployed  artifacts ar parent stage plus its own stage. Along with this it will
	// also fetch all artifacts generated by plugin at pre_cd or post_cd process (will use data_source in ci artifact table for this)

	if listingFilterOptions.UseCdStageQueryV2 {
		return buildQueryForArtifactsForCdStageV2(listingFilterOptions)
	}

	var queryParams []interface{}

	commonQuery := " from ci_artifact LEFT JOIN cd_workflow ON ci_artifact.id = cd_workflow.ci_artifact_id" +
		" LEFT JOIN cd_workflow_runner ON cd_workflow_runner.cd_workflow_id=cd_workflow.id " +
		" Where (((cd_workflow_runner.id in (select MAX(cd_workflow_runner.id) OVER (PARTITION BY cd_workflow.ci_artifact_id) FROM cd_workflow_runner inner join cd_workflow on cd_workflow.id=cd_workflow_runner.cd_workflow_id))" +
		" AND ((cd_workflow.pipeline_id = ? and cd_workflow_runner.workflow_type = ?) OR (cd_workflow.pipeline_id = ? AND cd_workflow_runner.workflow_type = ? AND cd_workflow_runner.status IN ('Healthy','Succeeded') )))" +
		" OR (ci_artifact.component_id = ? and ci_artifact.data_source = ?))" +
		" AND (ci_artifact.image LIKE ?)"

	queryParams = append(queryParams,
		listingFilterOptions.PipelineId,
		listingFilterOptions.StageType,
		listingFilterOptions.ParentId,
		listingFilterOptions.ParentStageType,
		listingFilterOptions.ParentId,
		listingFilterOptions.PluginStage,
		listingFilterOptions.SearchString)

	if len(listingFilterOptions.ExcludeArtifactIds) > 0 {
		commonQuery += " AND ci_artifact.id NOT IN (?)"
		queryParams = append(queryParams, pg.In(listingFilterOptions.ExcludeArtifactIds))
	}
	if cond, params := buildReleaseOrImageTagMatchConditionParams(listingFilterOptions.ReleaseOrImageTagMatch, listingFilterOptions.AppId, "ci_artifact.id", "ci_artifact.image"); cond != "" {
		commonQuery += cond
		queryParams = append(queryParams, params...)
	}

	totalCountQuery := "SELECT COUNT(DISTINCT ci_artifact.id) as total_count " + commonQuery
	selectQuery := "SELECT DISTINCT(ci_artifact.id), (" + totalCountQuery + ") "
	limitOffSetQuery := " order by ci_artifact.id desc LIMIT ? OFFSET ?"

	// Duplicate queryParams for the subquery
	finalQueryParams := append(queryParams, queryParams...)
	finalQueryParams = append(finalQueryParams, listingFilterOptions.Limit, listingFilterOptions.Offset)

	finalQuery := selectQuery + commonQuery + limitOffSetQuery
	return finalQuery, finalQueryParams
}

func buildQueryForArtifactsForCdStageV2(listingFilterOptions bean.ArtifactsListFilterOptions) (string, []interface{}) {
	var queryParams []interface{}

	whereCondition := " WHERE (id IN (" +
		" SELECT DISTINCT(cd_workflow.ci_artifact_id) as ci_artifact_id " +
		" FROM cd_workflow_runner" +
		" INNER JOIN cd_workflow ON cd_workflow.id = cd_workflow_runner.cd_workflow_id " +
		" AND (cd_workflow.pipeline_id = ? OR cd_workflow.pipeline_id = ?)" +
		"    WHERE (" +
		"            (cd_workflow.pipeline_id = ? AND cd_workflow_runner.workflow_type = ?)" +
		"            OR" +
		"            (cd_workflow.pipeline_id = ?" +
		"                AND cd_workflow_runner.workflow_type = ?" +
		"                AND cd_workflow_runner.status IN ('Healthy','Succeeded')" +
		"           )" +
		"      )   ) "

	queryParams = append(queryParams,
		listingFilterOptions.PipelineId,
		listingFilterOptions.ParentId,
		listingFilterOptions.PipelineId,
		listingFilterOptions.StageType,
		listingFilterOptions.ParentId,
		listingFilterOptions.ParentStageType)

	whereCondition += " OR (ci_artifact.component_id = ? AND ci_artifact.data_source = ?))"
	queryParams = append(queryParams, listingFilterOptions.ParentId, listingFilterOptions.PluginStage)

	if listingFilterOptions.SearchString != EmptyLikeRegex {
		whereCondition += " AND ci_artifact.image LIKE ?"
		queryParams = append(queryParams, listingFilterOptions.SearchString)
	}

	if len(listingFilterOptions.ExcludeArtifactIds) > 0 {
		whereCondition += " AND ci_artifact.id NOT IN (?)"
		queryParams = append(queryParams, pg.In(listingFilterOptions.ExcludeArtifactIds))
	}
	if cond, params := buildReleaseOrImageTagMatchConditionParams(listingFilterOptions.ReleaseOrImageTagMatch, listingFilterOptions.AppId, "ci_artifact.id", "ci_artifact.image"); cond != "" {
		whereCondition += cond
		queryParams = append(queryParams, params...)
	}

	selectQuery := " SELECT ci_artifact.*, COUNT(id) OVER() AS total_count FROM ci_artifact"
	orderByAndPaginated := " ORDER BY id DESC LIMIT ? OFFSET ?"
	queryParams = append(queryParams, listingFilterOptions.Limit, listingFilterOptions.Offset)

	finalQuery := selectQuery + whereCondition + orderByAndPaginated
	return finalQuery, queryParams
}

func BuildQueryForArtifactsForRollback(listingFilterOptions bean.ArtifactsListFilterOptions) (string, []interface{}) {
	var queryParams []interface{}

	commonQuery := " FROM cd_workflow_runner cdwr " +
		" INNER JOIN cd_workflow cdw ON cdw.id=cdwr.cd_workflow_id " +
		" INNER JOIN ci_artifact cia ON cia.id=cdw.ci_artifact_id " +
		" WHERE cdw.pipeline_id = ? AND cdwr.workflow_type = ?"

	queryParams = append(queryParams, listingFilterOptions.PipelineId, listingFilterOptions.StageType)

	if listingFilterOptions.SearchString != EmptyLikeRegex {
		commonQuery += " AND cia.image LIKE ?"
		queryParams = append(queryParams, listingFilterOptions.SearchString)
	}

	if len(listingFilterOptions.ExcludeWfrIds) > 0 {
		commonQuery += " AND cdwr.id NOT IN (?)"
		queryParams = append(queryParams, pg.In(listingFilterOptions.ExcludeWfrIds))
	}

	totalCountQuery := " SELECT COUNT(cia.id) as total_count " + commonQuery
	orderByQuery := " ORDER BY cdwr.id DESC "
	limitOffsetQuery := " LIMIT ? OFFSET ?"

	// Duplicate queryParams for the subquery
	finalQueryParams := append(queryParams, queryParams...)
	finalQueryParams = append(finalQueryParams, listingFilterOptions.Limit, listingFilterOptions.Offset)

	finalQuery := " SELECT cdwr.id as cd_workflow_runner_id,cdwr.triggered_by,cdwr.started_on,cia.*,(" + totalCountQuery + ") " + commonQuery + orderByQuery + limitOffsetQuery
	return finalQuery, finalQueryParams
}
