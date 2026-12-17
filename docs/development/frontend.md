# Frontend Development Guide

React 19.3 + TypeScript + Vite + CSS Modules single-page application in `web/`.

## Data Fetching, Suspense & Stale Feedback

- **Server state belongs exclusively in TanStack Query v5 (`web/src/queries/`)**:
  - `queryClient.ts`: shared `createQueryClient()` factory reused in production and isolated per test (`retry: false`).
  - `keys.ts`: hierarchical query keys (`meta`, `status`, `editions`, `edition`, `stories`, `memoryCounts`, `runs`).
  - `options.ts` & `hooks.ts`: reusable `queryOptions` / `infiniteQueryOptions` definitions and typed query hooks.
  - `mutations.ts`: `usePatchStoryMutation` and `useMarkEditionReadMutation` perform optimistic cache updates across all matching queries, field-scoped rollback + error toast on failure, and lightweight invalidation (`status`, `memoryCounts`, `editions`).
- **`AppContext.tsx` holds client-only preferences** (`theme`, `toggleTheme`) — never server data or ad-hoc `useEffect` fetch loops.
- **Suspense + `useDeferredValue` (Option A)**:
  - Use `useSuspenseQuery` and `useSuspenseInfiniteQuery` inside `<QueryErrorBoundary>` (combining a React error boundary with `QueryErrorResetBoundary`) and `<Suspense fallback={<...Skeleton />}>`.
  - TanStack Query v5 Suspense hooks do not support `placeholderData: keepPreviousData`. On filtered views (`ExplorePage`, `MemoryPage`), pass `useDeferredValue(filters)` into the query so changing filters keeps prior results mounted without re-suspending back to a skeleton.
  - Prevent request waterfalls by placing independent queries in separate `<Suspense>` boundaries or `useSuspenseQueries`.
  - Expected "missing edition" HTTP `404` (`edition_not_found`) on `/api/editions/latest` and `/api/editions/{date}` maps to `null` inside the `queryFn` (rendered as `<EmptyState>`), whereas `5xx` and network errors throw to `<QueryErrorBoundary>` with Retry.
- **Asymmetric `<StaleRegion>`**:
  - Sets `aria-busy={stale}` immediately and applies an asymmetric opacity transition: `data-stale="true"` dims to `opacity: 0.55` after a `100ms` delay (`transition: opacity 150ms ease 100ms`), while `data-stale="false"` returns immediately (`transition: opacity 150ms ease 0ms`). Fast LAN responses (< 100 ms) show zero flicker; slower refetches visibly indicate stale state.

## React 19.3 API Discipline

- **`useDeferredValue`**: filter inputs/params on `ExplorePage` and `MemoryPage`.
- **`startTransition` / `useTransition`**: non-blocking edition switches, tab switches, and triage updates.
- **`<ViewTransition>`**: use surgically in 2–3 high-value transitions only (Suspense content reveal, active briefing triage, `MemoryPage` tab switch). Never wrap large 50-item archive lists (`ExplorePage`). Neutralize animations under `@media (prefers-reduced-motion: reduce)` in `global.css` (`::view-transition-group(*) { animation-duration: 0.01ms !important; }`).
- **`<Activity>`**: use only on fixed sibling tabs (`MemoryPage` Saved/Viewed) to preserve expanded card state across tab switches. Never use `<Activity>` on animated accordions (it breaks CSS grid-row transitions) or across top-level routes.
- **`useEffectEvent`**: use for stable effect callbacks such as toast auto-dismiss timers (`Toast.tsx`).
- **Do not use `useOptimistic`**: TanStack Query cache mutations are the single source of truth across Briefing, Explore, Memory, and the navbar unread badge; layering `useOptimistic` creates split state.

## Presentational Purity, Linting & Formatting

- **`web/src/components/` is strictly presentational**:
  - Allowed: props, callbacks, and purely local UI state (`open`, `copied`, `openId`).
  - Forbidden: importing `../api/client`, `../app/AppContext`, or `../queries/*` (`import type` from `../api/types` is allowed).
  - Enforced mechanically by `oxlint` (`eslint/no-restricted-imports` override in `web/.oxlintrc.json`).
  - Application shell layout (`Layout.tsx`) lives in `web/src/app/`, and pages in `web/src/pages/` own URL state, `<QueryErrorBoundary>`, `<Suspense>`, queries, mutations, and toasts while passing props to presentational views.
  - **Future lazy per-card data**: if a card ever needs on-demand fetching (e.g. full-article excerpts), compose a Suspense container via `children` from the page/app layer (`<StoryCard><Suspense><LazyBlock /></Suspense></StoryCard>`) rather than render-props or breaking `web/src/components/` purity.
- **Tooling**: `oxlint` and `oxfmt` are provided natively by Nix (not installed as npm packages). Run `npm --prefix web run lint`, `npm --prefix web run format:check`, and `npm --prefix web run typecheck`.

## Instance-Configured i18n (`i18next` + `react-i18next`)

- **Static ES catalogs (single universal bundle)**: `web/src/i18n/locales/en.json` and `fr.json` are bundled via static ES imports (zero runtime HTTP locale fetches, zero Vite plugins). Avoid build-time locale compilation (e.g. per-locale Vite builds) because the single Go binary embeds one `web/dist` while `config.jsonc` selects the locale at runtime without rebuilding the Nix package. Revisit by switching static imports to Vite dynamic ``import(`./locales/${lang}.json`)`` if the catalog grows to many locales.
- **Instance language**: driven solely by `domain.language` from `GET /api/meta` (`"en"` default, `"fr"` supported; no UI language switcher). `web/src/app/MetaGate.tsx` runs under root `<Suspense>` to sync `<html lang>` and `i18next` before first paint, preventing any EN→FR flash.
- **Strict typing & formatting**:
  - `CustomTypeOptions` (`web/src/i18n/types.ts`) binds `t(...)` keys to `typeof en` so invalid keys fail `tsc --noEmit`.
  - Use `i18next` `Intl.PluralRules` (`_one`/`_other`) and `<Trans>` for inline markup.
  - Translate API errors via `translateError` (`errors.codes.<code>`, falling back to `errors.codes.unexpected`).
  - Pass explicit `locale` and `timeZone` (from `/api/meta`) into `web/src/lib/format.ts`, `titles.ts`, and `markdown.ts` — never hardcode `"fr-FR"` or `"Europe/Paris"`.
- **Automated catalog integrity (`web/src/i18n/catalog.test.ts`)** enforces five checks in `vitest` and `nix build`:
  1. Missing or orphan keys between `en.json` and `fr.json` (including plural pairs).
  2. Empty or whitespace-only translation strings.
  3. Identical `en`/`fr` strings forbidden unless listed in `SAME_IN_BOTH_LOCALES` (and stale allowlist entries fail the test).
  4. Exact parity of `{{var}}` interpolations and `<0>...</0>` `<Trans>` tags.
  5. Dead/unused key detection across `web/src/`.

## Testing Strategy

Tests are **colocated** (`*.test.ts` / `*.test.tsx`) with shared helpers in `web/src/test/` (`setup.ts`, `msw/`, `fixtures.ts`, `render.tsx`):

1. **Level 1 — Unit tests (Vitest + RTL, zero network, zero `QueryClient`)**: `i18n/catalog.test.ts`, `lib/*.test.ts`, `hooks/*.test.tsx`, and pure display components (`StoryCard`, `HandledSection`, `TopicFilter`, `Toast`).
2. **Level 2 — Page integration tests (Vitest + RTL + MSW)**: render pages through `renderWithProviders` with an isolated `QueryClient` and network-level MSW handlers covering skeletons, stale deferred transitions, optimistic triage + undo + rollback, 404 empty states, 500 error boundaries + retry, and locale rendering.
3. **Level 3 — Browser E2E (Playwright, future lane)**: runs against a real `newswatcher serve` binary on a temporary SQLite DB as a **separate out-of-sandbox lane**. Browser E2E tests are **never** part of `nix build` (see [Infrastructure](infra.md)).
