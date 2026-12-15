/*
 * Copyright (c) 2026. Devtron Inc.
 */

-- Lets an app-group define its membership by filter criteria (app status/project/tags)
-- instead of (or in addition to) an explicit, static resourceIds list. Nullable and only
-- meaningful for groupType = 'app-group' (resource_key = the app searchable key) -- env-groups
-- don't use this column.
ALTER TABLE resource_group ADD COLUMN filter_criteria JSONB;
