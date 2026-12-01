Feature: Hindsight Pages Compatibility
  As a stock Hindsight coding-agent plugin
  I want Bubo to serve the pages knowledge surface
  So that list_pages, read_page, search_pages, and capture_initiative work

  Scenario: Create folder and page, read tree, read page, search, and rename node
    Given a bank "pg_bank" exists
    And the bank "pg_bank" retains the fact "The API is deployed via Docker"
    When the client creates folder "Ops" in bank "pg_bank"
    Then the folder response must contain an id
    When the client creates page "Deploying the API" with source query "deployed Docker" in bank "pg_bank"
    Then the page create response must contain page_id mental_model_id and operation_id
    When the client gets "/v1/default/banks/pg_bank/pages/tree"
    Then the page tree must contain a page named "Deploying the API"
    And the page tree must contain a folder named "Ops"
    When the client reads the page "Deploying the API" from bank "pg_bank"
    Then the page body must mention "deployed via Docker"
    When the client searches pages for "deployed" in bank "pg_bank"
    Then the page search results must contain "Deploying the API"
    When the client patches the page node "Deploying the API" in bank "pg_bank" with name "Deploying the API v2"
    Then the response must be 200
    When the client reads the page "Deploying the API v2" from bank "pg_bank"
    Then the page name must be "Deploying the API v2"

  Scenario: Duplicate page name in the same folder returns 409
    Given a bank "pg_dup" exists
    When the client creates page "Runbook" with source query "deploy" in bank "pg_dup"
    Then the response must be 200
    When the client creates page "runbook" with source query "deploy" in bank "pg_dup"
    Then the response must be 409

  Scenario: Empty PATCH body and unknown node return contract errors
    Given a bank "pg_patch" exists
    When the client creates page "Patch Target" with source query "deploy" in bank "pg_patch"
    Then the response must be 200
    When the client patches page node "kp_missing" in bank "pg_patch" with no fields
    Then the response must be 400
    When the client patches page node "kp_missing" in bank "pg_patch" with name "Nope"
    Then the response must be 404
