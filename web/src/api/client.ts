// Minimal typed client for the Go JSON API (`/api/*`).

import type {
  EditionDetail,
  EditionsResponse,
  Importance,
  MarkReadResponse,
  Meta,
  RunsResponse,
  Status,
  StoriesResponse,
  Story,
  StoryStatePatch,
} from "./types";

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }

  get isNotFound(): boolean {
    return (
      this.status === 404 ||
      this.code === "edition_not_found" ||
      this.code === "story_not_found" ||
      this.code === "not_found"
    );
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
    throw new ApiError(0, "network_unreachable", "Server unreachable.");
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
    const body = (data && typeof data === "object" ? data : {}) as {
      code?: unknown;
      error?: unknown;
      message?: unknown;
    };
    const code =
      typeof body.code === "string" && body.code ? body.code : res.status === 404 ? "not_found" : "unexpected";
    const message =
      (typeof body.error === "string" && body.error) ||
      (typeof body.message === "string" && body.message) ||
      `HTTP ${res.status}${res.statusText ? ` ${res.statusText}` : ""}`;
    throw new ApiError(res.status, code, message);
  }

  return data as T;
}

export interface StoriesQueryParams {
  domain: string;
  saved?: boolean;
  viewed?: boolean;
  topic?: string;
  importance?: Importance | "";
  /** Inclusive edition date bounds (`YYYY-MM-DD`). */
  from?: string;
  to?: string;
  /** Case-insensitive search across title, hook, summary, why_it_matters, tags, and sources. */
  q?: string;
  limit?: number;
  offset?: number;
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

  story: (id: number, signal?: AbortSignal) => request<{ story: Story }>("GET", `/api/stories/${id}`, { signal }),

  stories: (query: StoriesQueryParams, signal?: AbortSignal) =>
    request<StoriesResponse>("GET", "/api/stories", { query: { ...query }, signal }),

  patchStory: (id: number, patch: StoryStatePatch) =>
    request<{ story: Story }>("PATCH", `/api/stories/${id}/state`, { body: patch }),

  runs: (domain: string, limit = 30, signal?: AbortSignal) =>
    request<RunsResponse>("GET", "/api/runs", { query: { domain, limit }, signal }),
};
