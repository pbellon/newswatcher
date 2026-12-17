// Shared API types mirroring the Go HTTP JSON contract (`/api/*`).

export type Importance = "top" | "standard" | "brief";
export type Feedback = "up" | "down";
export type RunStatus = "ok" | "partial" | "error" | "running" | (string & {});

export const API_ERROR_CODES = [
  "method_not_allowed",
  "not_found",
  "invalid_domain",
  "invalid_date",
  "invalid_id",
  "invalid_query",
  "invalid_json",
  "invalid_patch",
  "edition_not_found",
  "story_not_found",
  "internal_error",
  "network_unreachable",
  "unexpected",
] as const;

export type ApiErrorCode = (typeof API_ERROR_CODES)[number];

export interface Topic {
  id: string;
  name: string;
  description: string;
}

export interface Domain {
  id: string;
  name: string;
  language: string;
  topics: Topic[];
}

export interface Meta {
  default_domain: string;
  timezone: string;
  domains: Domain[];
}

export interface TopStory {
  id: number;
  topic: string;
  category: string;
  title: string;
  hook: string;
  primary_url: string;
}

export interface Status {
  edition_id: number | null;
  domain: string;
  date: string | null;
  generated_at: string | null;
  status: RunStatus | null;
  total_stories: number;
  unread_count: number;
  is_read: boolean;
  top_stories: TopStory[];
}

export interface Edition {
  id: number;
  domain: string;
  date: string;
  generated_at: string;
  status: RunStatus;
  model_used: string;
  raw_count: number;
  story_count: number;
  unread_count: number;
  read_at: string | null;
}

export interface StorySource {
  title: string;
  url: string;
  domain: string;
}

export interface Story {
  id: number;
  edition_id: number;
  edition_date: string;
  domain: string;
  topic: string;
  importance: Importance;
  rank: number;
  title: string;
  hook: string;
  summary: string;
  why_it_matters: string;
  sources: StorySource[] | null;
  tags: string[] | null;
  first_viewed_at: string | null;
  last_viewed_at: string | null;
  read_at: string | null;
  dismissed_at: string | null;
  saved_at: string | null;
  feedback: Feedback | null;
  feedback_reason: string | null;
}

export interface EditionDetail {
  edition: Edition;
  prev_date: string | null;
  next_date: string | null;
  stories: Story[];
}

export interface EditionsResponse {
  editions: Edition[];
}

export interface MarkReadResponse {
  edition_id: number;
  read_at: string | null;
  unread_count: number;
}

export interface StoriesResponse {
  stories: Story[];
  total: number;
}

export interface StoryStatePatch {
  read?: boolean;
  /** Mutually exclusive with `read: true`. */
  dismissed?: boolean;
  viewed?: boolean;
  saved?: boolean;
  feedback?: Feedback | "";
  feedback_reason?: string;
}

export interface TokenUsage {
  prompt_tokens: number;
  candidate_tokens: number;
  thought_tokens: number;
  total_tokens: number;
  search_queries: number;
}

export interface Run {
  id: number;
  domain: string;
  started_at: string;
  finished_at: string | null;
  duration_ms: number | null;
  status: RunStatus;
  items_fetched: number;
  stories_created: number;
  model_used: string;
  token_usage: TokenUsage | null;
  error_text: string | null;
}

export interface RunsResponse {
  runs: Run[];
}
