@slice7
Feature: Hybrid Multi-Strategy Recall with Reciprocal Rank Fusion
  As an AI agent
  I want multi-prong search combining semantic similarity, exact keywords, and graph connections
  So that recall retrieves the exact relevant memories without blind spots

  Background:
    Given a bank "search_bank" with the following memories in "search_bank.db":
      | id     | text                                                     | entities    |
      | mem_1  | Project Bubo was started in March 2024                   | Bubo        |
      | mem_2  | The mechanical owl Bubo was forged by Hephaestus         | Bubo, Heph  |
      | mem_3  | Athens is the historical capital of Greece               | Athens      |
      | mem_4  | Hephaestus is the Greek god of metallurgy and craftsmen  | Heph        |

  Scenario: Exact keyword search via FTS5 BM25
    When a recall request is issued with query "capital of Greece"
    Then "mem_3" must be ranked #1

  Scenario: Dense semantic similarity search
    When a recall request is issued with query "mythological automated bird creator"
    Then "mem_2" must be in the top 2 results

  Scenario: Graph co-occurrence expansion
    When a recall request queries "Who forged the owl?"
    Then the entity link between "Bubo" and "Hephaestus" expands the search
    And "mem_4" is pulled into candidate ranking via graph seed expansion

  Scenario: Reciprocal Rank Fusion (RRF) deduplication and scoring
    When candidates are retrieved across Semantic, BM25, and Graph arms
    Then candidates are merged using formula: score = sum(1.0 / (60 + rank))
    And duplicate IDs across retrieval arms are fused into a single scored item
