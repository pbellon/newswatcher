import { HttpResponse, http } from "msw";
import type { Edition, Meta, Run, Story, StoryStatePatch } from "../../api/types";
import { isActiveStory } from "../../lib/stories";
import { makeDefaultStories, makeEdition, makeMeta, makeRun } from "../fixtures";

export interface MockStore {
  meta: Meta;
  editions: Edition[];
  stories: Story[];
  runs: Run[];
}

function createInitialStore(): MockStore {
  const stories = makeDefaultStories();
  return {
    meta: makeMeta(),
    editions: [
      makeEdition({
        id: 1,
        date: "2026-12-16",
        story_count: stories.length,
        unread_count: stories.filter(isActiveStory).length,
      }),
    ],
    stories,
    runs: [
      makeRun({ id: 2, started_at: "2026-12-16T07:00:00Z", status: "ok" }),
      makeRun({
        id: 1,
        started_at: "2026-12-15T07:00:00Z",
        finished_at: "2026-12-15T07:00:41Z",
        duration_ms: 41_000,
        status: "partial",
        items_fetched: 31,
        stories_created: 12,
        error_text: "topic secu timed out after 120s",
      }),
    ],
  };
}

let store: MockStore = createInitialStore();

export function getMockStore(): MockStore {
  return store;
}

export function resetMockStore(seed?: Partial<MockStore>): void {
  store = { ...createInitialStore(), ...seed };
}

function editionWithCounts(edition: Edition): Edition {
  const edStories = store.stories.filter((s) => s.edition_id === edition.id);
  const unread = edStories.filter(isActiveStory).length;
  return {
    ...edition,
    story_count: edStories.length,
    unread_count: unread,
  };
}

function buildEditionDetail(edition: Edition) {
  const sortedDates = store.editions
    .filter((e) => e.domain === edition.domain)
    .map((e) => e.date)
    .sort();
  const idx = sortedDates.indexOf(edition.date);
  return {
    edition: editionWithCounts(edition),
    prev_date: idx > 0 ? sortedDates[idx - 1] : null,
    next_date: idx >= 0 && idx < sortedDates.length - 1 ? sortedDates[idx + 1] : null,
    stories: store.stories.filter((s) => s.edition_id === edition.id),
  };
}

export const handlers = [
  http.get("/api/meta", () => HttpResponse.json(store.meta)),

  http.get("/api/status", ({ request }) => {
    const url = new URL(request.url);
    const domain = url.searchParams.get("domain") || store.meta.default_domain;
    const latest = [...store.editions]
      .filter((e) => e.domain === domain)
      .sort((a, b) => b.date.localeCompare(a.date))[0];
    if (!latest) {
      return HttpResponse.json({
        edition_id: null,
        domain,
        date: null,
        generated_at: null,
        status: null,
        total_stories: 0,
        unread_count: 0,
        is_read: true,
        top_stories: [],
      });
    }
    const edStories = store.stories.filter((s) => s.edition_id === latest.id);
    const unread = edStories.filter(isActiveStory).length;
    return HttpResponse.json({
      edition_id: latest.id,
      domain,
      date: latest.date,
      generated_at: latest.generated_at,
      status: latest.status,
      total_stories: edStories.length,
      unread_count: unread,
      is_read: unread === 0,
      top_stories: edStories
        .filter((s) => s.importance === "top")
        .map((s) => ({
          id: s.id,
          topic: s.topic,
          category: s.topic,
          title: s.title,
          hook: s.hook,
          primary_url: s.sources?.[0]?.url ?? "",
        })),
    });
  }),

  http.get("/api/editions", ({ request }) => {
    const url = new URL(request.url);
    const domain = url.searchParams.get("domain") || store.meta.default_domain;
    const editions = store.editions
      .filter((e) => e.domain === domain)
      .sort((a, b) => b.date.localeCompare(a.date))
      .map(editionWithCounts);
    return HttpResponse.json({ editions });
  }),

  http.get("/api/editions/latest", ({ request }) => {
    const url = new URL(request.url);
    const domain = url.searchParams.get("domain") || store.meta.default_domain;
    const latest = [...store.editions]
      .filter((e) => e.domain === domain)
      .sort((a, b) => b.date.localeCompare(a.date))[0];
    if (!latest) {
      return HttpResponse.json({ code: "edition_not_found", error: "edition not found" }, { status: 404 });
    }
    return HttpResponse.json(buildEditionDetail(latest));
  }),

  http.get("/api/editions/:date", ({ params, request }) => {
    const url = new URL(request.url);
    const domain = url.searchParams.get("domain") || store.meta.default_domain;
    const found = store.editions.find((e) => e.domain === domain && e.date === params.date);
    if (!found) {
      return HttpResponse.json({ code: "edition_not_found", error: "edition not found" }, { status: 404 });
    }
    return HttpResponse.json(buildEditionDetail(found));
  }),

  http.post("/api/editions/:id/read", async ({ params, request }) => {
    const id = Number(params.id);
    const edition = store.editions.find((e) => e.id === id);
    if (!edition) {
      return HttpResponse.json({ code: "edition_not_found", error: "edition not found" }, { status: 404 });
    }
    const body = (await request.json().catch(() => ({}))) as { read?: boolean };
    const read = body.read ?? true;
    const now = new Date().toISOString();
    edition.read_at = read ? (edition.read_at ?? now) : null;
    store.stories = store.stories.map((s) => {
      if (s.edition_id !== id) return s;
      if (read) {
        return s.dismissed_at ? s : { ...s, read_at: s.read_at ?? now };
      }
      return { ...s, read_at: null, dismissed_at: null };
    });
    const unread = store.stories.filter((s) => s.edition_id === id && isActiveStory(s)).length;
    return HttpResponse.json({ edition_id: id, read_at: edition.read_at, unread_count: unread });
  }),

  http.get("/api/stories", ({ request }) => {
    const url = new URL(request.url);
    const domain = url.searchParams.get("domain") || store.meta.default_domain;
    const saved = url.searchParams.get("saved") === "true";
    const viewed = url.searchParams.get("viewed") === "true";
    const topic = url.searchParams.get("topic") ?? "";
    const importance = url.searchParams.get("importance") ?? "";
    const from = url.searchParams.get("from") ?? "";
    const to = url.searchParams.get("to") ?? "";
    const q = (url.searchParams.get("q") ?? "").trim().toLowerCase();
    const limit = Number(url.searchParams.get("limit") ?? "50");
    const offset = Number(url.searchParams.get("offset") ?? "0");

    let filtered = store.stories.filter((s) => s.domain === domain);
    if (saved) filtered = filtered.filter((s) => !!s.saved_at);
    if (viewed) filtered = filtered.filter((s) => (!!s.last_viewed_at || !!s.read_at) && !s.dismissed_at);
    if (topic) filtered = filtered.filter((s) => s.topic === topic);
    if (importance) filtered = filtered.filter((s) => s.importance === importance);
    if (from) filtered = filtered.filter((s) => s.edition_date >= from);
    if (to) filtered = filtered.filter((s) => s.edition_date <= to);
    if (q) {
      filtered = filtered.filter((s) => {
        const haystack = [
          s.title,
          s.hook,
          s.summary,
          s.why_it_matters,
          JSON.stringify(s.tags ?? []),
          JSON.stringify(s.sources ?? []),
        ]
          .join(" ")
          .toLowerCase();
        return haystack.includes(q);
      });
    }

    const total = filtered.length;
    const page = filtered.slice(offset, offset + limit);
    return HttpResponse.json({ stories: page, total });
  }),

  http.get("/api/stories/:id", ({ params }) => {
    const story = store.stories.find((s) => s.id === Number(params.id));
    if (!story) {
      return HttpResponse.json({ code: "story_not_found", error: "story not found" }, { status: 404 });
    }
    return HttpResponse.json({ story });
  }),

  http.patch("/api/stories/:id/state", async ({ params, request }) => {
    const id = Number(params.id);
    const idx = store.stories.findIndex((s) => s.id === id);
    if (idx < 0) {
      return HttpResponse.json({ code: "story_not_found", error: "story not found" }, { status: 404 });
    }
    const patch = (await request.json()) as StoryStatePatch;
    if (patch.read === true && patch.dismissed === true) {
      return HttpResponse.json(
        { code: "invalid_patch", error: "read and dismissed are mutually exclusive" },
        { status: 400 },
      );
    }
    const now = new Date().toISOString();
    const current = store.stories[idx];
    const next: Story = { ...current };
    if (patch.read === true) {
      next.read_at = current.read_at ?? now;
      next.dismissed_at = null;
    } else if (patch.read === false) {
      next.read_at = null;
    }
    if (patch.dismissed === true) {
      next.dismissed_at = current.dismissed_at ?? now;
      next.read_at = null;
    } else if (patch.dismissed === false) {
      next.dismissed_at = null;
    }
    if (patch.saved !== undefined) {
      next.saved_at = patch.saved ? (current.saved_at ?? now) : null;
    }
    if (patch.viewed) {
      next.first_viewed_at = current.first_viewed_at ?? now;
      next.last_viewed_at = now;
    }
    store.stories[idx] = next;
    return HttpResponse.json({ story: next });
  }),

  http.get("/api/runs", ({ request }) => {
    const url = new URL(request.url);
    const domain = url.searchParams.get("domain") || store.meta.default_domain;
    return HttpResponse.json({ runs: store.runs.filter((r) => r.domain === domain) });
  }),
];
