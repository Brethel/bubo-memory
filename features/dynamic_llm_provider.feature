Feature: Dynamic LLM Provider Negotiation
  As a developer switching models during agent sessions
  I want Bubo to adopt model and endpoint settings from per-request headers
  So that I never have to restart the daemon or manage static environment variables

  @slice5
  Scenario: Passing custom provider via request headers
    Given Bubo is listening on "unix:///tmp/bubo.sock"
    When a retain request is sent with headers:
      | Header           | Value                         |
      | X-LLM-Base-URL   | https://api.deepseek.com/v1   |
      | X-LLM-Model      | deepseek-chat                 |
      | X-LLM-Key        | sk-secret-12345               |
    Then Bubo must dispatch the fact extraction prompt to "https://api.deepseek.com/v1"
    And the request to DeepSeek must specify model "deepseek-chat"
    And the API key "sk-secret-12345" must be used for authorization
    And the key must be redacted in all internal logs

  @slice5
  Scenario: Passing browser OAuth access token (e.g. Gemini Antigravity)
    Given Bubo is listening on "unix:///tmp/bubo.sock"
    When a retain request is sent with headers:
      | Header           | Value                                                         |
      | X-LLM-Base-URL   | https://generativelanguage.googleapis.com/v1beta/openai/      |
      | X-LLM-Model      | gemini-2.0-flash                                              |
      | X-LLM-Key        | ya29.a0AfH6SMC...oauth-access-token...                        |
    Then Bubo must dispatch the call with header "Authorization: Bearer ya29.a0AfH6SMC...oauth-access-token..."
    And the token must be redacted in all internal logs

  @slice5
  Scenario: Upstream 401 token expiration propagation
    Given Bubo receives a request with an expired token in "X-LLM-Key"
    When upstream returns HTTP 401 Unauthorized
    Then Bubo must return HTTP 401 Unauthorized to the client harness
    And the response must carry the "X-Correlation-ID" for tracing
