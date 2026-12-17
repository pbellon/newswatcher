import type { Edition, EditionDetail, Meta, Run, Story, Topic } from "../api/types";

export const DEFAULT_TOPICS: Topic[] = [
  { id: "ia", name: "Artificial Intelligence", description: "Models, agents, and research." },
  { id: "dev", name: "Software Development", description: "Languages, frameworks, and tools." },
  { id: "secu", name: "Security", description: "Critical vulnerabilities and supply-chain events." },
];

export const FRENCH_TOPICS: Topic[] = [
  { id: "ia", name: "Intelligence artificielle", description: "Modèles, agents et recherche." },
  { id: "dev", name: "Développement informatique", description: "Langages, frameworks et outils." },
  { id: "secu", name: "Sécurité informatique", description: "Vulnérabilités critiques et supply chain." },
];

export function makeMeta(overrides: Partial<Meta> = {}): Meta {
  return {
    default_domain: "tech",
    timezone: "UTC",
    domains: [
      {
        id: "tech",
        name: "Tech Briefing",
        language: "en",
        topics: DEFAULT_TOPICS,
      },
    ],
    ...overrides,
  };
}

export function makeFrenchMeta(): Meta {
  return makeMeta({
    timezone: "Europe/Paris",
    domains: [
      {
        id: "tech",
        name: "Veille Tech",
        language: "fr",
        topics: FRENCH_TOPICS,
      },
    ],
  });
}

export function makeEdition(overrides: Partial<Edition> = {}): Edition {
  return {
    id: 1,
    domain: "tech",
    date: "2026-12-16",
    generated_at: "2026-12-16T07:05:00Z",
    status: "ok",
    model_used: "gemini-4-hydrogen",
    raw_count: 42,
    story_count: 4,
    unread_count: 4,
    read_at: null,
    ...overrides,
  };
}

export function makeStory(overrides: Partial<Story> = {}): Story {
  const id = overrides.id ?? 1;
  return {
    id,
    edition_id: 1,
    edition_date: "2026-12-16",
    domain: "tech",
    topic: "ia",
    importance: "standard",
    rank: id,
    title: `Story title #${id}`,
    hook: `Concise hook for story #${id}.`,
    summary: `Detailed summary for story #${id}.\n\nSecond paragraph with context.`,
    why_it_matters: `Strategic impact of story #${id}.`,
    sources: [
      {
        title: "Example Source",
        url: `https://example.com/articles/story-${id}`,
        domain: "example.com",
      },
    ],
    tags: ["ai", "release"],
    first_viewed_at: null,
    last_viewed_at: null,
    read_at: null,
    dismissed_at: null,
    saved_at: null,
    feedback: null,
    feedback_reason: null,
    ...overrides,
  };
}

export function makeDefaultStories(): Story[] {
  return [
    makeStory({
      id: 1,
      topic: "ia",
      importance: "top",
      rank: 1,
      title: "Frontier models face independent safety audits",
      hook: "A bipartisan coalition seeks mandatory pre-deployment audits.",
      sources: [
        { title: "wvia.org", url: "https://wvia.org/news/states-sue-ai-giants-over-safety", domain: "wvia.org" },
      ],
      tags: ["ai", "regulation"],
    }),
    makeStory({
      id: 2,
      topic: "dev",
      importance: "top",
      rank: 2,
      title: "Kubernetes 1.38 stabilizes pod-level resource scaling",
      hook: "Dynamic resource allocation reaches general availability.",
      sources: [
        { title: "Kubernetes Blog", url: "https://kubernetes.io/blog/2026/12/k8s-1-38", domain: "kubernetes.io" },
      ],
      tags: ["kubernetes", "infra"],
    }),
    makeStory({
      id: 3,
      topic: "dev",
      importance: "standard",
      rank: 1,
      title: "GitHub retires legacy direct npm publish tokens",
      hook: "Granular tokens without 2FA will stop working in February.",
      sources: [
        { title: "GitHub Blog", url: "https://github.blog/changelog/npm-2fa-publishing", domain: "github.blog" },
      ],
      tags: ["npm", "github"],
    }),
    makeStory({
      id: 4,
      topic: "secu",
      importance: "brief",
      rank: 1,
      title: "OpenSSL ships urgent memory-corruption patch",
      hook: "Affects TLS 1.3 handshakes on server deployments.",
      sources: [
        { title: "OpenSSL Advisory", url: "https://openssl.org/news/secadv/20261216.txt", domain: "openssl.org" },
      ],
      tags: ["cve", "tls"],
    }),
  ];
}

export function makeEditionDetail(overrides: Partial<EditionDetail> = {}): EditionDetail {
  const stories = overrides.stories ?? makeDefaultStories();
  const unread = stories.filter((s) => !s.read_at && !s.dismissed_at).length;
  return {
    edition: makeEdition({ story_count: stories.length, unread_count: unread }),
    prev_date: "2026-12-15",
    next_date: null,
    stories,
    ...overrides,
  };
}

export function makeRun(overrides: Partial<Run> = {}): Run {
  return {
    id: 2,
    domain: "tech",
    started_at: "2026-12-16T07:00:00Z",
    finished_at: "2026-12-16T07:01:02Z",
    duration_ms: 62_000,
    status: "ok",
    items_fetched: 54,
    stories_created: 18,
    model_used: "gemini-4-hydrogen",
    token_usage: {
      prompt_tokens: 12_128,
      candidate_tokens: 12_317,
      thought_tokens: 10_330,
      total_tokens: 34_775,
      search_queries: 22,
    },
    error_text: null,
    ...overrides,
  };
}
