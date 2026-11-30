Feature: Retain and Fact Extraction
  As an AI agent
  I want conversations decomposed into atomic facts
  So that episodic memories can be indexed and queried

  @slice4
  Scenario: Decomposing a conversation turn into facts
    Given a memory bank "dev_bank" exists
    When the client retains:
      """
      I spoke with Bob today. We decided to rewrite the memory engine in Go because Python was too slow.
      """
    Then the facts table in "dev_bank.db" should contain:
      | fact_type   | text                                             |
      | experience  | User spoke with Bob today                        |
      | experience  | Team decided to rewrite the memory engine in Go  |
      | world       | Python was too slow                              |
    And full-text index "memory_fts" should index each extracted fact
    And entity "Bob" should be linked to the conversation memory

  Scenario: Extracting facts preserves dotted identifiers, filesystem paths, and URLs without shredding
    Given a memory bank "dev_bank" exists
    When the client retains:
      """
      The POST /ob/onboarding/v1/transhipment endpoint lives in Ouribank.OB.MS.Onboarding (branch rc/homologacao-v2, NVO-772), not in Ouribank.OB.WKR.Orquestrador. The Orquestrador only reads the persisted QSA from DBOBC01 tables TBOBC_DadosAcionista and TBOBC_DadosRepresentanteLegal.
      """
    Then the facts table in "dev_bank.db" should contain:
      | fact_type   | text                                                                                                                                                          |
      | experience  | The POST /ob/onboarding/v1/transhipment endpoint lives in Ouribank.OB.MS.Onboarding (branch rc/homologacao-v2, NVO-772), not in Ouribank.OB.WKR.Orquestrador |
      | experience  | The Orquestrador only reads the persisted QSA from DBOBC01 tables TBOBC_DadosAcionista and TBOBC_DadosRepresentanteLegal                                      |

