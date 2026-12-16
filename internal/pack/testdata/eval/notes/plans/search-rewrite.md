# Search rewrite

## Goal
Replace the substring search with a ranked index so results sort by relevance.

## Approach
Tokenize titles and bodies, score with BM25, and boost title matches.

## Open questions
Whether stemming helps for short queries.
