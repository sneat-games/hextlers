---
format: https://specscore.org/feature-specification
status: Implementing
---

# Feature: Public extension ownership

> [SpecsCore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/sneat-games/hextlers/spec/features/public-extensions?op=explore) | [Edit](https://specscore.studio/app/github.com/sneat-games/hextlers/spec/features/public-extensions?op=edit) | [Ask question](https://specscore.studio/app/github.com/sneat-games/hextlers/spec/features/public-extensions?op=ask) | [Request change](https://specscore.studio/app/github.com/sneat-games/hextlers/spec/features/public-extensions?op=request-change) |
**Status:** Implementing
**Source Ideas:** —

## Summary

Use one public hextlers-ext-{id} repository per extension and verify pinned offline snapshots.

## Problem

Extension authors need a public source, a reviewable release and a game that keeps working offline. Maintaining editable copies in the game would create competing owners.

## Behavior

#### REQ: source

Every extension, including first-party gameplay, has a dedicated public GitHub repository named hextlers-ext-{id}. The manifest id is authoritative. The official ones live under sneat-games. Other authors may use their own accounts. Keep the public spec, policy, model, proof requirements, licence and independently runnable tests with the extension. Test fixtures never enter the shipped catalogue.

#### REQ: lock

Record the owner, full upstream main commit, feature path and exact file digests per ID. The game vendors reviewed files for deterministic builds. Derive the repository name from the ID. Verify upstream main ancestry and file bytes without executing fetched code. Keep the host integration API and documentation separate from vendored assets. Lint the spec in both repositories. Digest upstream bytes before projection. Only the repository-specific Studio banner may be projected. Verify its exact derived contents and fail on banner tampering.

## Dependencies

- rule-composition

## Acceptance Criteria

### AC: independence

**Given** a dedicated extension, **when** its CI runs, **then** it uses a pinned host, checks the selected fingerprint against its own source, runs the Lean comparison with its dependencies and detects a policy mutation.

### AC: integrity

**Given** the game lock, **when** an asset is missing, extra or altered, the ID is incorrect, or a revision is unrelated to upstream main, **then** verification fails. Offline checks must validate the local content without network access. Every build must use the same validated snapshot.

## Open Questions

Which long-term archive and update policy supports delisted third-party packs? Community code remains outside this trusted path.

---
*This document follows the https://specscore.org/feature-specification*
