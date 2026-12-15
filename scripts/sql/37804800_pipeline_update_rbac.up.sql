-- Add updatepipeline to the applications resource whitelist so custom roles can grant or withhold editing
-- existing CI/CD pipelines independently of config editing.
-- Enforcement is opt-in via ENFORCE_UPDATE_PIPELINE_RBAC. Lowercase because the casbin store lowercases
-- policy actions on AddPolicy while enforcement passes the action unchanged.
UPDATE rbac_policy_resource_detail
SET allowed_actions = array_cat(allowed_actions, ARRAY ['updatepipeline']),
    updated_on      = now()
WHERE resource = 'applications'
  AND allowed_actions IS NOT NULL
  AND NOT ('updatepipeline' = ANY (allowed_actions));
