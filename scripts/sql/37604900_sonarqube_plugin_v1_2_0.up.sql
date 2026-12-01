INSERT INTO "plugin_parent_metadata" ("id", "name", "identifier", "description", "type", "icon", "deleted", "created_on", "created_by", "updated_on", "updated_by")
SELECT nextval('id_seq_plugin_parent_metadata'), 'Sonarqube v1.1.0', 'sonarqube-v1-1-0', 'Enhance your workflow with continuous code quality and code security using the Sonarqube plugin', 'PRESET', 'https://raw.githubusercontent.com/devtron-labs/devtron/main/assets/sonarqube-plugin-icon.png', 'f', 'now()', 1, 'now()', 1
WHERE NOT EXISTS (
    SELECT 1 FROM plugin_parent_metadata WHERE identifier = 'sonarqube-v1-1-0' AND deleted = false
);

UPDATE plugin_metadata
SET plugin_parent_metadata_id = (SELECT id FROM plugin_parent_metadata WHERE identifier = 'sonarqube-v1-1-0' AND deleted = false),
    plugin_version = '1.1.0'
WHERE name = 'Sonarqube v1.1.0'
  AND (plugin_parent_metadata_id IS NULL OR plugin_parent_metadata_id = 0)
  AND deleted = false;

UPDATE plugin_metadata
SET is_latest = false
WHERE plugin_parent_metadata_id = (SELECT id FROM plugin_parent_metadata WHERE identifier = 'sonarqube-v1-1-0' AND deleted = false)
  AND is_latest = true;

INSERT INTO "plugin_metadata" ("id", "name", "description", "deleted", "created_on", "created_by", "updated_on", "updated_by", "plugin_parent_metadata_id", "plugin_version", "is_deprecated", "is_latest")
VALUES (nextval('id_seq_plugin_metadata'), 'Sonarqube v1.1.0', 'Enhance your workflow with continuous code quality and code security using the Sonarqube plugin', 'f', 'now()', 1, 'now()', 1,
        (SELECT id FROM plugin_parent_metadata WHERE identifier = 'sonarqube-v1-1-0' AND deleted = false), '1.2.0', false, true);

INSERT INTO "plugin_stage_mapping" ("plugin_id", "stage_type", "created_on", "created_by", "updated_on", "updated_by")
VALUES ((SELECT id FROM plugin_metadata WHERE plugin_version = '1.2.0' AND name = 'Sonarqube v1.1.0' AND deleted = false), 0, 'now()', 1, 'now()', 1);

INSERT INTO "plugin_pipeline_script" ("id", "script", "type", "deleted", "created_on", "created_by", "updated_on", "updated_by")
VALUES (nextval('id_seq_plugin_pipeline_script'),
    '#!/bin/sh
repoName=""
branchName=""

# Extract repoName and branchName from the git material request
FetchRepoBranchNameFunction() {
    CiMaterialsRequests=$GIT_MATERIAL_REQUEST
    materials=$(echo $CiMaterialsRequests | tr "|" "\n")
    for material in $materials
    do
        data=$(echo $material | tr "," "\n")
        repo_name=$(echo "$data" | sed -n ''1p'')
        branch_name=$(echo "$data" | sed -n ''3p'')
        repoName="${repoName}-$repo_name"
        branchName="${branchName}-$branch_name"
    done
    repoName="${repoName#-}"
    branchName="${branchName#-}"
}

GlobalSonarqubeProjectName=""
GlobalSonarqubeBranchName=""
RunAsRootUser=$(echo "$RunAsRootUser" | tr ''[:upper:]'' ''[:lower:]'')
UsePropertiesFileFromProject=$(echo "$UsePropertiesFileFromProject" | tr ''[:upper:]'' ''[:lower:]'')
CheckForSonarAnalysisReport=$(echo "$CheckForSonarAnalysisReport" | tr ''[:upper:]'' ''[:lower:]'')
AbortPipelineOnPolicyCheckFailed=$(echo "$AbortPipelineOnPolicyCheckFailed" | tr ''[:upper:]'' ''[:lower:]'')

SonarqubeScanFunction() {
    echo -e "\n********** Starting the scanning ************"
    if [ -z "$SonarContainerImage" ]; then
        SonarContainerImage="sonarsource/sonar-scanner-cli"
    fi

    # Scanner images >= 10.0.0.1370_5.0.1 run as a non-root user (uid 1000) by default
    DockerUserFlag=""
    if [ -z "$RunAsRootUser" ] || [ "$RunAsRootUser" = "true" ]; then
        DockerUserFlag="-u 0"
        echo "Running sonar scanner as root user"
    elif [ -n "$SonarScannerUser" ]; then
        DockerUserFlag="-u $SonarScannerUser"
        echo "Running sonar scanner as user $SonarScannerUser"
    else
        echo "Running sonar scanner as the image default user"
    fi

    docker run --rm $DockerUserFlag -e SONAR_HOST_URL="$SonarqubeEndpoint" -e SONAR_TOKEN="$SonarqubeApiKey" -v "/$PWD:/usr/src" "$SonarContainerImage"
    SonarScanStatusCode=$?
    echo -e "\nStatus code of sonarqube scanning command : $SonarScanStatusCode"
    
    if [ "$SonarScanStatusCode" -ne 0 ]; then
        echo -e "****** Sonarqube scanning command failed to run *********"
        exit 1
    fi

    if [ "$CheckForSonarAnalysisReport" = "true" ]; then
        sleep 10
        status=$(curl -fsS -u "${SonarqubeApiKey}:" "${SonarqubeEndpoint}/api/qualitygates/project_status?projectKey=${GlobalSonarqubeProjectName}&branch=${SonarqubeBranchName}")
        project_status=$(echo "$status" | jq -r ''.projectStatus.status // empty'' 2>/dev/null)
        if [ -z "$project_status" ]; then
            echo "****** Could not retrieve SonarQube quality gate status ******"
            if [ "$AbortPipelineOnPolicyCheckFailed" = "true" ]; then
                echo "*********  Exiting Build *********"
                exit 1
            fi
        fi
        export SonarqubeProjectStatus=$project_status
        echo "*********  SonarQube Policy Report  *********"
        echo "$status"
        if [ "$AbortPipelineOnPolicyCheckFailed" = "true" ] && [ "$project_status" = "ERROR" ]; then
            echo "*********  SonarQube Policy Violated *********"
            echo "*********  Exiting Build *********"
            exit 1
        elif [ "$AbortPipelineOnPolicyCheckFailed" = "true" ] && [ "$project_status" = "OK" ]; then
            echo "*********  SonarQube Policy Passed *********"
        fi
    else
        echo -e "\nFinding the Vulnerabilities and High hotspots in source code ........\n"
        sleep 5
        SonarqubeVulnerabilities=$(curl -sS -u "${SonarqubeApiKey}:" --location "${SonarqubeEndpoint}/api/issues/search?componentKeys=${GlobalSonarqubeProjectName}&types=VULNERABILITY" | jq ".issues | length")
        SonarqubeHighHotspots=$(curl -sS -u "${SonarqubeApiKey}:" --location "${SonarqubeEndpoint}/api/hotspots/search?project=${GlobalSonarqubeProjectName}" | jq ''[.hotspots[]? | select(.vulnerabilityProbability=="HIGH")] | length'')
        export SonarqubeVulnerabilities=${SonarqubeVulnerabilities:-0}
        export SonarqubeHighHotspots=${SonarqubeHighHotspots:-0}
        echo "Total Sonarqube Vulnerability: $SonarqubeVulnerabilities"
        echo "Total High Hotspots:  $SonarqubeHighHotspots"
        export TotalSonarqubeIssues=$((SonarqubeVulnerabilities + SonarqubeHighHotspots))
        echo "Total number of issues found by sonarqube scanner : $TotalSonarqubeIssues"
        echo -e "For analysis report please visit ${SonarqubeEndpoint}/dashboard?id=${GlobalSonarqubeProjectName}"
    fi
}

FetchRepoBranchNameFunction
if [ -z "$SonarqubeProjectPrefixName" ]; then
    SonarqubeProjectPrefixName=$repoName
fi
if [ -z "$SonarqubeBranchName" ]; then
    SonarqubeBranchName=$branchName
fi

PathToCodeDir=/devtroncd$CheckoutPath
cd "$PathToCodeDir" 

if [ -n "$SonarqubeProjectKey" ]; then
    GlobalSonarqubeProjectName=$SonarqubeProjectKey
    GlobalSonarqubeBranchName="master"
else
    GlobalSonarqubeProjectName=$SonarqubeProjectPrefixName-$SonarqubeBranchName
    GlobalSonarqubeBranchName=$SonarqubeBranchName
fi

if [ -z "$UsePropertiesFileFromProject" ] || [ "$UsePropertiesFileFromProject" = "false" ]; then
    echo "sonar.projectKey=$GlobalSonarqubeProjectName" > sonar-project.properties
fi

echo -e "\n********** Sonarqube Project Name : $GlobalSonarqubeProjectName , Sonarqube Branch name : $SonarqubeBranchName ***********"
if [ -z "$GlobalSonarqubeProjectName" ] || [ -z "$SonarqubeBranchName" ]; then
    echo -e "\n****** Sonarqube Project Name and Sonarqube branch name should not be empty *********"
    exit 1
fi

if [ -z "$SonarqubeApiKey" ]; then
    echo "************* Sonarqube analysis api key has not been provided *************"
    exit 1
fi
if [ -z "$SonarqubeEndpoint" ]; then
    echo "********** Sonarqube endpoint URL has not been provided ********* "
    exit 1
fi

echo -e "\n*********Creating Sonarqube project **********"
curl -u ${SonarqubeApiKey}: --location --request POST "${SonarqubeEndpoint}/api/projects/create?name=${GlobalSonarqubeProjectName}&mainBranch=${SonarqubeBranchName}&project=${GlobalSonarqubeProjectName}"
CreateProjectStatusCode=$?
if [ "$CreateProjectStatusCode" -ne 0 ]; then
    echo -e "****** Sonarqube project create command failed to run *********"
    exit 1
else
    SonarqubeScanFunction
fi',
    'SHELL',
    'f',
    'now()',
    1,
    'now()',
    1
);


INSERT INTO "plugin_step" ("id", "plugin_id", "name", "description", "index", "step_type", "script_id", "deleted", "created_on", "created_by", "updated_on", "updated_by")
VALUES (nextval('id_seq_plugin_step'), (SELECT id FROM plugin_metadata WHERE plugin_version = '1.2.0' AND name = 'Sonarqube v1.1.0' AND deleted = false),
        'Step 1', 'Step 1 - Sonarqube v1.2.0', '1', 'INLINE', (SELECT last_value FROM id_seq_plugin_pipeline_script), 'f', 'now()', 1, 'now()', 1);

INSERT INTO "plugin_step_variable" ("id", "plugin_step_id", "name", "format", "description", "is_exposed", "allow_empty_value", "default_value", "value", "variable_type", "value_type", "previous_step_index", "variable_step_index", "variable_step_index_in_plugin", "reference_variable_name", "deleted", "created_on", "created_by", "updated_on", "updated_by")
VALUES
(nextval('id_seq_plugin_step_variable'), (SELECT ps.id FROM plugin_metadata p INNER JOIN plugin_step ps ON ps.plugin_id = p.id WHERE p.plugin_version = '1.2.0' AND p.name = 'Sonarqube v1.1.0' AND p.deleted = false AND ps."index" = 1 AND ps.deleted = false),
 'SonarqubeProjectPrefixName', 'STRING', 'This is the SonarQube project prefix name. If not provided, the prefix name is automatically generated.', 't', 't', null, null, 'INPUT', 'NEW', null, 1, null, null, 'f', 'now()', 1, 'now()', 1),
(nextval('id_seq_plugin_step_variable'), (SELECT ps.id FROM plugin_metadata p INNER JOIN plugin_step ps ON ps.plugin_id = p.id WHERE p.plugin_version = '1.2.0' AND p.name = 'Sonarqube v1.1.0' AND p.deleted = false AND ps."index" = 1 AND ps.deleted = false),
 'SonarqubeBranchName', 'STRING', 'Branch name to be used to send the scanned result on sonarqube project', 't', 't', null, null, 'INPUT', 'NEW', null, 1, null, null, 'f', 'now()', 1, 'now()', 1),
(nextval('id_seq_plugin_step_variable'), (SELECT ps.id FROM plugin_metadata p INNER JOIN plugin_step ps ON ps.plugin_id = p.id WHERE p.plugin_version = '1.2.0' AND p.name = 'Sonarqube v1.1.0' AND p.deleted = false AND ps."index" = 1 AND ps.deleted = false),
 'SonarqubeProjectKey', 'STRING', 'Project key of sonarqube account', 't', 't', null, null, 'INPUT', 'NEW', null, 1, null, null, 'f', 'now()', 1, 'now()', 1),
(nextval('id_seq_plugin_step_variable'), (SELECT ps.id FROM plugin_metadata p INNER JOIN plugin_step ps ON ps.plugin_id = p.id WHERE p.plugin_version = '1.2.0' AND p.name = 'Sonarqube v1.1.0' AND p.deleted = false AND ps."index" = 1 AND ps.deleted = false),
 'CheckForSonarAnalysisReport', 'BOOL', 'Boolean value - true or false. Set true to poll for generated report from sonarqube.', 't', 't', null, null, 'INPUT', 'NEW', null, 1, null, null, 'f', 'now()', 1, 'now()', 1),
(nextval('id_seq_plugin_step_variable'), (SELECT ps.id FROM plugin_metadata p INNER JOIN plugin_step ps ON ps.plugin_id = p.id WHERE p.plugin_version = '1.2.0' AND p.name = 'Sonarqube v1.1.0' AND p.deleted = false AND ps."index" = 1 AND ps.deleted = false),
 'AbortPipelineOnPolicyCheckFailed', 'BOOL', 'Boolean value - true or false. Set true to abort on report check failed', 't', 't', null, null, 'INPUT', 'NEW', null, 1, null, null, 'f', 'now()', 1, 'now()', 1),
(nextval('id_seq_plugin_step_variable'), (SELECT ps.id FROM plugin_metadata p INNER JOIN plugin_step ps ON ps.plugin_id = p.id WHERE p.plugin_version = '1.2.0' AND p.name = 'Sonarqube v1.1.0' AND p.deleted = false AND ps."index" = 1 AND ps.deleted = false),
 'UsePropertiesFileFromProject', 'BOOL', 'Boolean value - true or false. Set true to use source code sonar-properties file.', 't', 'f', 'false', null, 'INPUT', 'NEW', null, 1, null, null, 'f', 'now()', 1, 'now()', 1),
(nextval('id_seq_plugin_step_variable'), (SELECT ps.id FROM plugin_metadata p INNER JOIN plugin_step ps ON ps.plugin_id = p.id WHERE p.plugin_version = '1.2.0' AND p.name = 'Sonarqube v1.1.0' AND p.deleted = false AND ps."index" = 1 AND ps.deleted = false),
 'SonarqubeEndpoint', 'STRING', 'Sonarqube endpoint URL', 't', 'f', null, null, 'INPUT', 'NEW', null, 1, null, null, 'f', 'now()', 1, 'now()', 1),
(nextval('id_seq_plugin_step_variable'), (SELECT ps.id FROM plugin_metadata p INNER JOIN plugin_step ps ON ps.plugin_id = p.id WHERE p.plugin_version = '1.2.0' AND p.name = 'Sonarqube v1.1.0' AND p.deleted = false AND ps."index" = 1 AND ps.deleted = false),
 'CheckoutPath', 'STRING', 'Checkout path of git material', 't', 't', null, null, 'INPUT', 'NEW', null, 1, null, null, 'f', 'now()', 1, 'now()', 1),
(nextval('id_seq_plugin_step_variable'), (SELECT ps.id FROM plugin_metadata p INNER JOIN plugin_step ps ON ps.plugin_id = p.id WHERE p.plugin_version = '1.2.0' AND p.name = 'Sonarqube v1.1.0' AND p.deleted = false AND ps."index" = 1 AND ps.deleted = false),
 'SonarqubeApiKey', 'STRING', 'API token of the sonarqube account (passed to the scanner as SONAR_TOKEN)', 't', 'f', null, null, 'INPUT', 'NEW', null, 1, null, null, 'f', 'now()', 1, 'now()', 1),
(nextval('id_seq_plugin_step_variable'), (SELECT ps.id FROM plugin_metadata p INNER JOIN plugin_step ps ON ps.plugin_id = p.id WHERE p.plugin_version = '1.2.0' AND p.name = 'Sonarqube v1.1.0' AND p.deleted = false AND ps."index" = 1 AND ps.deleted = false),
 'SonarContainerImage', 'STRING', 'Container image used for sonar scanning. Defaults to the latest sonarsource/sonar-scanner-cli.', 't', 't', 'sonarsource/sonar-scanner-cli', null, 'INPUT', 'NEW', null, 1, null, null, 'f', 'now()', 1, 'now()', 1),
(nextval('id_seq_plugin_step_variable'), (SELECT ps.id FROM plugin_metadata p INNER JOIN plugin_step ps ON ps.plugin_id = p.id WHERE p.plugin_version = '1.2.0' AND p.name = 'Sonarqube v1.1.0' AND p.deleted = false AND ps."index" = 1 AND ps.deleted = false),
 'RunAsRootUser', 'BOOL', 'Boolean value - true or false. Run the scanner container as root (default true). Scanner images from 10.x run as a non-root user that cannot read the checked-out code unless it has permission.', 't', 't', 'true', null, 'INPUT', 'NEW', null, 1, null, null, 'f', 'now()', 1, 'now()', 1),
(nextval('id_seq_plugin_step_variable'), (SELECT ps.id FROM plugin_metadata p INNER JOIN plugin_step ps ON ps.plugin_id = p.id WHERE p.plugin_version = '1.2.0' AND p.name = 'Sonarqube v1.1.0' AND p.deleted = false AND ps."index" = 1 AND ps.deleted = false),
 'SonarScannerUser', 'STRING', 'Used only when RunAsRootUser is false. User/UID to run the scanner container as (e.g. 1000). The checked-out code must be readable by this user. Leave empty to use the image default user.', 't', 't', null, null, 'INPUT', 'NEW', null, 1, null, null, 'f', 'now()', 1, 'now()', 1),
(nextval('id_seq_plugin_step_variable'), (SELECT ps.id FROM plugin_metadata p INNER JOIN plugin_step ps ON ps.plugin_id = p.id WHERE p.plugin_version = '1.2.0' AND p.name = 'Sonarqube v1.1.0' AND p.deleted = false AND ps."index" = 1 AND ps.deleted = false),
 'TotalSonarqubeIssues', 'STRING', 'Total issues in the scanned code result from the sum of vulnerabilities and high hotspots', 't', 'f', null, null, 'OUTPUT', 'NEW', null, 1, null, null, 'f', 'now()', 1, 'now()', 1),
(nextval('id_seq_plugin_step_variable'), (SELECT ps.id FROM plugin_metadata p INNER JOIN plugin_step ps ON ps.plugin_id = p.id WHERE p.plugin_version = '1.2.0' AND p.name = 'Sonarqube v1.1.0' AND p.deleted = false AND ps."index" = 1 AND ps.deleted = false),
 'SonarqubeHighHotspots', 'STRING', 'Total number of SonarQube hotspots (HIGH) in the source code', 't', 'f', null, null, 'OUTPUT', 'NEW', null, 1, null, null, 'f', 'now()', 1, 'now()', 1),
(nextval('id_seq_plugin_step_variable'), (SELECT ps.id FROM plugin_metadata p INNER JOIN plugin_step ps ON ps.plugin_id = p.id WHERE p.plugin_version = '1.2.0' AND p.name = 'Sonarqube v1.1.0' AND p.deleted = false AND ps."index" = 1 AND ps.deleted = false),
 'SonarqubeProjectStatus', 'STRING', 'Quality gate status of Sonarqube Project, it may be "ERROR", "OK", "NONE"', 't', 'f', null, null, 'OUTPUT', 'NEW', null, 1, null, null, 'f', 'now()', 1, 'now()', 1),
(nextval('id_seq_plugin_step_variable'), (SELECT ps.id FROM plugin_metadata p INNER JOIN plugin_step ps ON ps.plugin_id = p.id WHERE p.plugin_version = '1.2.0' AND p.name = 'Sonarqube v1.1.0' AND p.deleted = false AND ps."index" = 1 AND ps.deleted = false),
 'SonarqubeVulnerabilities', 'STRING', 'Total number of SonarQube vulnerabilities in the source code', 't', 'f', null, null, 'OUTPUT', 'NEW', null, 1, null, null, 'f', 'now()', 1, 'now()', 1);

INSERT INTO "plugin_step_variable" ("id", "plugin_step_id", "name", "format", "description", "is_exposed", "allow_empty_value", "value", "variable_type", "value_type", "variable_step_index", "reference_variable_name", "deleted", "created_on", "created_by", "updated_on", "updated_by")
VALUES (nextval('id_seq_plugin_step_variable'), (SELECT ps.id FROM plugin_metadata p INNER JOIN plugin_step ps ON ps.plugin_id = p.id WHERE p.plugin_version = '1.2.0' AND p.name = 'Sonarqube v1.1.0' AND p.deleted = false AND ps."index" = 1 AND ps.deleted = false),
        'GIT_MATERIAL_REQUEST', 'STRING', 'git material data', false, true, 3, 'INPUT', 'GLOBAL', 1, 'GIT_MATERIAL_REQUEST', 'f', 'now()', 1, 'now()', 1);
