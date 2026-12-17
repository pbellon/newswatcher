---
name: maintain-knowledge
description: Promote only verified, durable Newswatcher engineering knowledge without doc bloat.
---

# Maintain Knowledge

Use this skill after a verified bug fix, explicit architectural decision, or recurring pitfall. Its default outcome is **persist nothing**.

## Admission Gate

Persist a note only when it is verified and at least one condition holds:

- It is costly or non-obvious to derive from current source and tests.
- It is expected to survive multiple refactorings.
- Misunderstanding it risks security, credentials, data integrity, or broken builds.
- It captures a reproduced failure alongside a verified prevention mechanism.
- It records an explicit trade-off whose rationale and revisit condition matter.

Never persist temporary task state, one-off corrections, unverified assumptions, volatile Nix hashes (`vendorHash`, `npmDepsHash`), dependency version snapshots, file inventories, or behavior already clear from code, schemas, or tests.

## Choose the Strongest Form

1. **Mechanical check first**: if a rule can be enforced by a Go test, Vitest test, `oxlint` rule, `oxfmt`, TypeScript type, or NixOS assertion, encode it there instead of in prose.
2. **Existing doc under `docs/`**: add or refine the single canonical rule in the matching guide (`architecture.md` or `development/{backend,frontend,infra}.md`).
3. **Skill under `.agents/skills/`**: only for genuinely repeatable multi-step procedures. Never duplicate domain rules inside a skill.

## Curate Instead of Accumulating

1. Check [docs/index.md](../../../docs/index.md) and current source before writing anything.
2. Prefer editing, merging, shortening, or deleting outdated text over appending new sections.
3. Keep one canonical home per rule — never copy the same rule across `AGENTS.md`, `README.md`, `docs/`, and skills.
4. When a refactor makes a doc paragraph redundant with source or lint rules, delete the paragraph.
5. Keep `docs/index.md` in sync whenever a document is added, renamed, or removed.

## Verification

1. Cite the concrete source, test, or command that backs the change.
2. Verify all relative Markdown links resolve and no personal hostnames, paths, or secrets were introduced.
3. Run the smallest applicable verification gate from [AGENTS.md](../../../AGENTS.md).
