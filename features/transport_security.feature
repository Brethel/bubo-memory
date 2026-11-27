Feature: Transport Layer & Local Security
  As a developer running local agents
  I want Unix Domain Sockets for safe, collision-free IPC
  And loopback TCP for standard HTTP clients

  @slice3
  Scenario: Connecting via Unix Domain Socket
    Given Bubo is configured to listen on "unix:///tmp/bubo.sock"
    When Bubo starts up
    Then the socket file "/tmp/bubo.sock" must exist
    And its file mode permissions must be exactly 0600 (owner read/write only)
    And an HTTP request over the socket to "/health" returns 200 OK

  @slice3
  Scenario: Cleaning up stale sockets on restart
    Given a dead socket file exists at "/tmp/bubo.sock"
    When Bubo starts up with "unix:///tmp/bubo.sock"
    Then Bubo removes the dead socket and starts successfully without crashing
