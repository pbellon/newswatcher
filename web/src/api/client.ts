// Client typé minimal pour l'API JSON Go. Pas de BFF : le front parle à `/api/*`.

import type {
  EditionDetail,
  Importance,
  EditionsResponse,
  ItemsResponse,
  MarkReadResponse,
  Meta,
  RunsResponse,
  Status,
  StoriesResponse,
  StoryDetail,
  StoryStatePatch,
  Story,
} from "./types";

export class ApiError extends Error {
  readonly status: number;

  constructor(status: number, message: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
  }

  get isNotFound(): boolean {
    return this.status === 404;
  }
}

type Query = Record<string, string | number | boolean | null | undefined>;

function buildUrl(path: string, query?: Query): string {
  const params = new URLSearchParams();
  if (query) {
    for (const [key, value] of Object.entries(query)) {
      if (value === undefined || value === null || value === "" || value === false) continue;
      params.set(key, String(value));
    }
  }
  const qs = params.toString();
  return qs ? `${path}?${qs}` : path;
}

async function request<T>(
  method: string,
  path: string,
  options: { query?: Query; body?: unknown; signal?: AbortSignal } = {},
): Promise<T> {
  const init: RequestInit = {
    method,
    signal: options.signal,
    headers: { Accept: "application/json" },
  };
  if (options.body !== undefined) {
    init.body = JSON.stringify(options.body);
    init.headers = { ...init.headers, "Content-Type": "application/json" };
  }

  let res: Response;
  try {
    res = await fetch(buildUrl(path, options.query), init);
  } catch (err) {
    if (err instanceof DOMException && err.name === "AbortError") throw err;
    throw new ApiError(0, "Serveur injoignable. Vérifie que Newswatcher tourne et que le réseau est disponible.");
  }

  const text = await res.text();
  let data: unknown = null;
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      data = null;
    }
  }

  if (!res.ok) {
    const body = (data && typeof data === "object" ? data : {}) as { error?: unknown; message?: unknown };
    const message =
      (typeof body.error === "string" && body.error) ||
      (typeof body.message === "string" && body.message) ||
      `Erreur ${res.status}${res.statusText ? ` — ${res.statusText}` : ""}`;
    throw new ApiError(res.status, message);
  }

  return data as T;
}

export const api = {
  meta: (signal?: AbortSignal) => request<Meta>("GET", "/api/meta", { signal }),

  status: (domain: string, signal?: AbortSignal) =>
    request<Status>("GET", "/api/status", { query: { domain }, signal }),

  editions: (domain: string, limit = 30, signal?: AbortSignal) =>
    request<EditionsResponse>("GET", "/api/editions", { query: { domain, limit }, signal }),

  latestEdition: (domain: string, signal?: AbortSignal) =>
    request<EditionDetail>("GET", "/api/editions/latest", { query: { domain }, signal }),

  edition: (date: string, domain: string, signal?: AbortSignal) =>
    request<EditionDetail>("GET", `/api/editions/${encodeURIComponent(date)}`, { query: { domain }, signal }),

  markEditionRead: (id: number, read = true) =>
    request<MarkReadResponse>("POST", `/api/editions/${id}/read`, { body: { read } }),

  story: (id: number, signal?: AbortSignal) => request<StoryDetail>("GET", `/api/stories/${id}`, { signal }),

  stories: (
    query: {
      domain: string;
      saved?: boolean;
      viewed?: boolean;
      topic?: string;
      importance?: Importance | "";
      /** Bornes sur la date d'édition (YYYY-MM-DD, incluses). */
      from?: string;
      to?: string;
      /** Recherche dans titre, accroche, résumé, « pourquoi », tags et sources. */
      q?: string;
      limit?: number;
      offset?: number;
    },
    signal?: AbortSignal,
  ) => request<StoriesResponse>("GET", "/api/stories", { query, signal }),

  patchStory: (id: number, patch: StoryStatePatch) =>
    request<{ story: Story }>("PATCH", `/api/stories/${id}/state`, { body: patch }),

  items: (
    query: {
      domain: string;
      topic?: string;
      source?: string;
      q?: string;
      from?: string;
      to?: string;
      limit?: number;
      offset?: number;
    },
    signal?: AbortSignal,
  ) => request<ItemsResponse>("GET", "/api/items", { query, signal }),

  runs: (domain: string, limit = 30, signal?: AbortSignal) =>
    request<RunsResponse>("GET", "/api/runs", { query: { domain, limit }, signal }),
};

export function errorMessage(err: unknown): string {
  if (err instanceof ApiError) return err.message;
  if (err instanceof Error) return err.message;
  return "Erreur inattendue.";
}
