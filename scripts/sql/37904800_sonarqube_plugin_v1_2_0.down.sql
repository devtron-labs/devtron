-- Rollback of the Sonarqube plugin v1.2.0 registration.
--
-- Idempotent: once the 1.2.0 row is gone every statement selects an empty set, so a
-- second run changes nothing.

DELETE FROM plugin_step_variable
WHERE plugin_step_id IN (
    SELECT ps.id
    FROM plugin_metadata p
    INNER JOIN plugin_step ps ON ps.plugin_id = p.id
    WHERE p.name = 'Sonarqube v1.1.0' AND p.plugin_version = '1.2.0' AND p.deleted = false
);

-- The step holds the only reference to its script and the FK stops the script going
-- first, so delete the step and carry its script_id out with RETURNING. (The original
-- looked the script up *after* deleting the step, which always matched nothing and left
-- the script row orphaned.)
WITH deleted_steps AS (
    DELETE FROM plugin_step
    WHERE plugin_id IN (
        SELECT id FROM plugin_metadata
        WHERE name = 'Sonarqube v1.1.0' AND plugin_version = '1.2.0' AND deleted = false
    )
    RETURNING script_id
)
DELETE FROM plugin_pipeline_script
WHERE id IN (SELECT script_id FROM deleted_steps WHERE script_id IS NOT NULL);

DELETE FROM plugin_stage_mapping
WHERE plugin_id IN (
    SELECT id FROM plugin_metadata
    WHERE name = 'Sonarqube v1.1.0' AND plugin_version = '1.2.0' AND deleted = false
);

DELETE FROM plugin_metadata
WHERE name = 'Sonarqube v1.1.0' AND plugin_version = '1.2.0' AND deleted = false;

-- Hand "latest" back to the remaining version. Selected by id rather than by a fixed
-- version string: step 2 of the up migration only renames 1.0.0 to 1.1.0 on installations
-- where the row was not yet linked to a parent, so either value can be in place here.
UPDATE plugin_metadata
SET is_latest = true
WHERE id = (
    SELECT id FROM plugin_metadata
    WHERE name = 'Sonarqube v1.1.0' AND plugin_version <> '1.2.0' AND deleted = false
    ORDER BY id DESC
    LIMIT 1
)
AND is_latest = false;
