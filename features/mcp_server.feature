Feature: Scoped MCP Server Layer
  As an MCP-aware coding agent
  I want a deliberately small MCP tool surface for retain, recall, reflect, prepare, and status
  So that I can persist and retrieve project memory safely without destructive or cross-bank access

  Scenario: MCP server exposes only the 5 memory tools and no destructive operations
    Given an MCP server is connected for bank "project_alpha"
    When the agent lists the available MCP tools
    Then the MCP tool list must be exactly "prepare, recall, reflect, retain, status"
    And no destructive bank administration tool is exposed

  Scenario: Agent retains, recalls, reflects, and inspects status through MCP
    Given an MCP server is connected for bank "project_alpha"
    When the agent calls MCP tool "retain" with content "Primary database was migrated to SQLite3." and tag "infra"
    And the agent calls MCP tool "recall" with query "Primary database SQLite3"
    Then the MCP recall result must contain "Primary database was migrated to SQLite3"
    When the agent calls MCP tool "reflect" with query "What is the primary database?"
    Then the MCP reflect result must state "Primary database was migrated to SQLite3" with a verifiable citation
    When the agent calls MCP tool "status"

    Then the MCP status result must report bank "project_alpha" as available with 1 fact and 1 observation

  Scenario: Prepare assembles bounded context for a task and skips trivial prompts
    Given an MCP server is connected for bank "project_alpha"
    And context mapping "auth_service" to "user-svc" of kind "entity" exists in "project_alpha"
    And the agent calls MCP tool "retain" with content "The auth_service uses Ed25519 tokens for session signing." and tag "security"
    When the agent calls MCP tool "prepare" for task "Update auth_service token verification"
    Then the MCP prepare result must include delimited memory context mentioning "Ed25519" and "user-svc"
    When the agent calls MCP tool "prepare" for task "good morning"
    Then the MCP prepare result must be marked skipped with empty context

  Scenario: Post-tool ambient retain filters routine read tools and redacts inline secrets
    Given an MCP server is connected for bank "project_alpha"
    When the agent calls MCP tool "retain" for tool "ls" with content "README.md go.mod internal/"
    Then the MCP retain call must be marked skipped
    When the agent calls MCP tool "retain" for tool "edit" with content "Configured provider key sk-live-998877665544332211 for deployment pipeline."
    Then the MCP status result must report bank "project_alpha" as available with 1 fact and 1 observation
    And recalling "deployment pipeline" via MCP must not expose "sk-live-998877665544332211"

  Scenario: Scoped MCP server rejects cross-bank access
    Given an MCP server is connected for bank "project_alpha"
    And bank "project_beta" exists
    When the agent calls MCP tool "recall" targeting bank "project_beta" with query "database"
    Then the MCP tool call must fail with a cross-bank authorization error

  Scenario: Explicit MCP retain round-trips one intact fact with a verifiable hash
    Given an MCP server is connected for bank "project_alpha"
    When the agent calls MCP tool "retain" with content "The POST /ob/onboarding/v1/transhipment endpoint lives in Ouribank.OB.MS.Onboarding (branch rc/homologacao-v2, NVO-772), not in Ouribank.OB.WKR.Orquestrador" and tag "topology"
    Then the MCP retain output must report exactly 1 fact with content hash of the stored text
    And recalling "Ouribank.OB.MS.Onboarding transhipment endpoint" via MCP must return the full sentence intact
    And recalling "/home/brethel/.pi/agent/skills" via MCP must not return a path fragment fact

  Scenario: Fragment facts never become observations
    Given an MCP server is connected for bank "project_alpha"
    When the agent calls MCP tool "retain" for tool "edit" with content "pi/agent/skills/ouribank-authenticated-browser/SKILL"
    Then the MCP status result must report bank "project_alpha" as available with 1 fact and 0 observations
    And no consolidation triage call is made for the fragment fact

  Scenario: MCP server publishes harness-neutral instructions and readOnlyHint annotations
    Given an MCP server is connected for bank "project_alpha"
    When the agent lists the available MCP tools
    Then the MCP initialize instructions must mention "prepare", "recall", and "retain"
    And the MCP tools "prepare, recall, reflect, status" must have readOnlyHint true

  Scenario: Ambient retain enforces state-changing tool allowlist, read_only flag, and wider secret redaction
    Given an MCP server is connected for bank "project_alpha"
    When the agent calls MCP tool "retain" for tool "mssql_query" with content "SELECT cpf FROM clients"
    Then the MCP retain call must be marked skipped
    When the agent calls MCP tool "retain" with read_only true and content "Read-only tool output"
    Then the MCP retain call must be marked skipped
    When the agent calls MCP tool "retain" for tool "edit" with content "Updated auth header eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTYifQ.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c and CPF 123.456.789-00 in test fixture"
    Then recalling "Updated auth header" via MCP must not expose "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTYifQ.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c"
    And recalling "Updated auth header" via MCP must not expose "123.456.789-00"

  Scenario: Prepare and recall exclude unrelated topic noise and legacy fragments
    Given an MCP server is connected for bank "project_alpha"
    And the agent calls MCP tool "retain" with content "The transhipment endpoint POST /ob/onboarding/v1/transhipment lives in Ouribank.OB.MS.Onboarding on branch rc/homologacao-v2 for ticket NVO-774." and tag "transbordo"
    And the agent calls MCP tool "retain" with content "The SinergyRH vacation overlap spreadsheet compares employee leave periods and flags scheduling conflicts." and tag "payroll"
    And the agent calls MCP tool "retain" for tool "edit" with content "pi/agent/skills/ouribank-authenticated-browser/SKILL"
    When the agent calls MCP tool "prepare" for task "Build the SinergyRH vacation overlap conflict report"
    Then the MCP prepare result must include delimited memory context mentioning "SinergyRH" and "scheduling conflicts"
    And the MCP prepare result must not mention "NVO-774" or "pi/agent/skills"



  Scenario: HTTP daemon serves Hindsight endpoints under /v1/ and MCP over /mcp
    Given Bubo HTTP daemon is running with "/v1/" and "/mcp"
    And bank "project_alpha" is created via Hindsight HTTP PUT "/v1/default/banks/project_alpha"
    And an MCP HTTP client connects to "/mcp?bank_id=project_alpha"
    When the agent calls MCP tool "retain" with content "HTTP MCP transport stores facts in SQLite3." and tag "mcp"
    Then a Hindsight HTTP recall on "/v1/default/banks/project_alpha/memories/recall" for "HTTP MCP transport" must return 2 results
    And an MCP HTTP client connection to "/mcp?bank_id=..%2Fbad" must be rejected

