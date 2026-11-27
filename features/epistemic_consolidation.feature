@slice6
Feature: Epistemic Consolidation (The Memory That Learns)
  As an intelligent memory system
  I want observations to synthesize, evolve, and handle contradictions
  So that long-term agent beliefs mirror real-world updates

  Scenario: A novel fact creates a new observation
    Given an empty bank "learner_bank"
    When a fact "Dev server runs on port 8080" is retained
    Then an observation should be created with text "Dev server runs on port 8080"
    And its proof_count should be 1
    And its history array should be empty

  Scenario: A corroborating fact strengthens an observation
    Given an observation exists: "User prefers dark mode in all editors" with proof_count 1
    When a new fact "User set their IDE theme to dark mode" is retained
    Then no new observation should be created
    And the existing observation's proof_count should be incremented to 2

  Scenario: A contradictory fact supersedes an observation and logs history
    Given an observation exists: "Primary database is PostgreSQL" with proof_count 2
    When a new fact "Primary database was migrated to SQLite3" is retained
    Then the observation text should update to "Primary database is SQLite3"
    And its proof_count should be 3
    And its history JSON array should contain:
      | old_text                        | reason                          |
      | Primary database is PostgreSQL  | Migrated to SQLite3 on retain   |

  Scenario: Transient small-talk is ignored during consolidation
    Given an observation exists: "Server port is 8080"
    When a conversational fact "User said good morning" is retained
    Then the observation table should remain completely unchanged
