@slice8
Feature: Disposition-Guided Reflect
  As an agent reasoning over memory
  I want synthesized answers grounded strictly in verified observations
  So that hallucinations are avoided

  Scenario: Reflecting with verifiable citations
    Given an observation exists: "User API rate limit is 100 requests per minute" with id "obs_rate"
    When a reflect request is submitted: "What is my rate limit?"
    Then the response text must state "100 requests per minute"
    And the "based_on" memories must contain "obs_rate"

  Scenario: Reflecting over conflicting observations
    Given an observation history shows a migration from PostgreSQL to SQLite
    When a reflect request asks: "Are we currently using PostgreSQL?"
    Then the response must clarify that PostgreSQL was retired in favor of SQLite
