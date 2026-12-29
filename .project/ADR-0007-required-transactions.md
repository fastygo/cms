# ADR-0007: Required Transactions

- **Status:** Accepted
- **Date:** 2026-12-29
- **Repository:** `fastygo/cms`

## Context

A store adapter that hid `ports.Transactor` let multi-step actions write partially.

## Decision

- Every multi-step action runs in `CoreService.Atomic`.
- Without a transactional store the action fails with `domain.ErrTransactionRequired` before writing.

## Consequences

- Store adapters must forward `WithinTx` or implement `ports.Unwrapper`.
