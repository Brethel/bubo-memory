Feature: Hindsight v1 Wire Contract Compatibility
  As a stock Hindsight coding-agent plugin
  I want Bubo to accept the Hindsight v1 wire shapes without modification
  So that existing clients work unchanged against the /v1/ HTTP surface

  Scenario: Retain tolerates Hindsight-only fields and returns contract shape
    Given a Hindsight-shaped retain with unknown fields into bank "hg_bank"
    Then the retain response must be 200 with success true

  Scenario: Recall and reflect accept Hindsight budget enums
    Given a Hindsight-shaped retain with unknown fields into bank "hg_bank"
    When the client recalls with budget "low" and extra fields
    Then the recall response must be 200
    When the client reflects with budget "high"
    Then the reflect response must be 200

  Scenario: Document listing returns document IDs and totals
    When the client retains document "doc_list_1" with content "Document list marker." into bank "hg_docs" 1 times
    When the client gets "/v1/default/banks/hg_docs/documents?limit=10"
    Then the document list must contain "doc_list_1" with total 1

  Scenario: Document listing filters by query and tags
    When the client retains document "doc_tagged" with content "Deploy uses PostgreSQL." into bank "hg_docs_filter" 1 times
    When the client gets "/v1/default/banks/hg_docs_filter/documents?q=PostgreSQL&tags=diag&tags_match=all"
    Then the document list must have total 0
    When the client gets "/v1/default/banks/hg_docs_filter/documents?q=Deploy"
    Then the document list must contain "doc_tagged" with total 1

  Scenario: Bank list returns created banks
    When the client puts empty body to "/v1/default/banks/hg_listed"
    Then the response must be 200
    When the client gets "/v1/default/banks"
    Then the bank list must contain "hg_listed"

  Scenario: Bank profile exposes Hindsight BankProfileResponse shape
    When the client puts bank "hg_profile" with mission "Ship the CLI."
    Then the response must be 200
    When the client gets "/v1/default/banks/hg_profile"
    Then the bank profile must have bank_id "hg_profile" and mission "Ship the CLI."
    When the client patches bank "hg_profile" with mission "Ship the TUI."
    Then the response must be 200
    When the client gets "/v1/default/banks/hg_profile"
    Then the bank profile must have bank_id "hg_profile" and mission "Ship the TUI."

  Scenario: Bank create accepts empty body and PATCH compatibility
    When the client puts empty body to "/v1/default/banks/hg_shape"
    Then the response must be 200
    When the client patches bank "hg_shape" with name "Renamed"
    Then the response must be 200

  Scenario: Bank IDs with colons are accepted and stored safely
    When the client creates bank "coding-agent::demo"
    Then the bank creation response must be 200
    And the bank file on disk must not contain the colon

  Scenario: Retain into a missing bank auto-creates it
    When the client retains into missing bank "hg_autocreate"
    Then the retain response must be 200 with success true
    And the bank "hg_autocreate" must exist afterwards

  Scenario: Unknown routes return the Hindsight JSON 404 shape and version is published
    When the client gets "/v1/version"
    Then the response must be 200
    When the client gets "/version"
    Then the response must be 200
    When the client gets "/v1/nonexistent"
    Then the response must be 404 with JSON detail "Not Found"

  Scenario: Optional API token protects the Hindsight surface when configured
    Given Bubo is running with API token "dogfood-secret"
    When the client gets "/health" without a token
    Then the response must be 200
    When the client gets "/v1/version" without a token
    Then the response must be 401 with JSON detail
    When the client gets "/v1/version" with token "wrong-token"
    Then the response must be 401 with JSON detail
    When the client gets "/v1/version" with token "dogfood-secret"
    Then the response must be 200
    When the client deletes bank "hg_sec" with token "dogfood-secret"
    Then the response must be 200

  Scenario: Async retain operation_id is idempotent
    When the client posts an async retain with operation "op_once" to "/v1/default/banks/hg_idem/memories"
    Then the response must be 200
    When the client posts the same async retain with operation "op_once" to "/v1/default/banks/hg_idem/memories"
    Then the response must be 200
    And the retain response operation_id must be "op_once"

  Scenario: Async retain returns stable operation_id acknowledgement
    When the client posts an async retain with operation "op_bdd_1" to "/v1/default/banks/hg_async/memories"
    Then the response must be 200
    And the retain response operation_id must be "op_bdd_1"

  Scenario: Hindsight-shaped JSON detail error bodies on validation and missing-bank errors
    When the client posts "{}" to "/v1/default/banks/hg_err/memories"
    Then the response must be 400 with JSON detail
    When the client posts a valid query to missing bank recall "/v1/default/banks/hg_missing/memories/recall"
    Then the response must be 404 with JSON detail "bank not found"
    When the client posts a valid query to missing bank reflect "/v1/default/banks/hg_missing/reflect"
    Then the response must be 404 with JSON detail "bank not found"
    When the client posts an invalid budget enum to "/v1/default/banks/hg_err/reflect"
    Then the response must be 400 with JSON detail

  Scenario: Retaining the same document_id upserts by default and appends when update_mode is append
    When the client retains document "doc_s1" with content "Probe: the deploy window is Friday 18h." into bank "hg_upsert" 3 times
    And the client recalls "deploy window" from bank "hg_upsert" with type "world"
    Then the recall result count must be 1
    When the client retains document "doc_s1" with content "Probe: rollback window is Friday 19h." and update_mode "append" into bank "hg_upsert"

    And the client recalls "window Friday" from bank "hg_upsert" with type "world"
    Then the recall result count must be 2

