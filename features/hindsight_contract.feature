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
    When the client gets "/v1/nonexistent"
    Then the response must be 404 with JSON detail "Not Found"
