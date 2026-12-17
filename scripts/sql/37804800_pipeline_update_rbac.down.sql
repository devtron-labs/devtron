UPDATE rbac_policy_resource_detail
SET allowed_actions = array_remove(allowed_actions, 'updatepipeline'),
    updated_on      = now()
WHERE resource = 'applications'
  AND allowed_actions IS NOT NULL;
