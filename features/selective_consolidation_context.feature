@slice6
Feature: Selective Consolidation Gating and Lightweight Context Mapping
  As an agent memory runtime
  I want low-signal facts skipped and aliases normalized
  So that consolidation stays durable, cheap, and context-aware

  Scenario: Ephemeral facts do not trigger consolidation
    Given an observation exists: "Server port is 8080"
    And the LLM triage call counter is 0
    When a conversational fact "User said good morning" is retained
    Then the LLM triage call counter should remain 0
    And the observation table should remain unchanged

  Scenario: Corroborating facts pass the similarity gate
    Given an observation exists: "User prefers dark mode in all editors"
    And a matching fact has similarity above the consolidation threshold
    When the corroborating fact is retained
    Then the LLM Epistemic Update Prompt should be called once
    And the existing observation proof_count should increment atomically

  Scenario: Contradictory facts supersede atomically
    Given an observation exists: "Primary database is PostgreSQL"
    And a contradictory fact passes the durability gate
    When the fact "Primary database was migrated to SQLite3" is retained
    Then the strict verdict "supersedes" should be applied
    And observations, memory_fts, history, and entity_links should commit together

  Scenario: Context aliases normalize entity links
    Given context mapping alias "auth_service" maps to canonical "user-svc"
    When a fact mentioning entity "auth_service" is retained
    Then entity_links should contain "user-svc"
    And entity_links should not contain an "auth_service" alias node

  Scenario: Recall and reflect inject only relevant context mappings
    Given context mappings "auth_service" -> "user-svc" and "billing" -> "payments"
    When a recall query mentions "auth_service"
    Then the prompt context should contain the "user-svc" mapping
    And the prompt context should not contain the unrelated "billing" mapping
