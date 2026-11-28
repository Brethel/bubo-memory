Feature: Bank Lifecycle, Physical File Separation, and Concurrency
  As an AI agent runtime
  I want memory banks to be stored in dedicated SQLite files
  So that projects never cross-pollinate, context is isolated, and concurrent writers do not block

  @slice1
  Scenario: Creating a bank initializes a dedicated database file
    Given Bubo is running with data directory "/tmp/bubo_data"
    When the client sends a PUT request to "/v1/default/banks/project_alpha" with name "Alpha Project"
    Then the response status should be 200
    And the file "/tmp/bubo_data/project_alpha.db" must exist on disk
    And the database should have WAL mode enabled

  @slice1
  Scenario: Path traversal injection is rejected
    When the client sends a PUT request to "/v1/default/banks/..%2F..%2Fetc%2Fpasswd"
    Then the response status should be 400
    And no file outside the data directory should be accessed or created

  @slice9
  Scenario: Physical database data isolation
    Given bank "project_alpha" exists in "project_alpha.db"
    And bank "project_beta" exists in "project_beta.db"
    When a fact "SuperSecretKey = 9999" is retained into "project_alpha"
    Then a recall query for "SuperSecretKey" in "project_beta" must return 0 results
    And a direct SQLite inspection of "project_beta.db" shows 0 records

  @slice9
  Scenario: Concurrent writes across separate projects do not lock

    Given bank "project_alpha" exists
    And bank "project_beta" exists
    When 5 concurrent retain requests are sent to "project_alpha"
    And 5 concurrent retain requests are sent to "project_beta" simultaneously
    Then all 10 requests should complete with status 200
    And zero "sqlite3_busy" or lock timeout errors should occur
