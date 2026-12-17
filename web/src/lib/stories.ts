// Pure helpers for story triage state and topic labels.

import type { TFunction } from "i18next";
import type { Story, Topic } from "../api/types";

/** A story is active (unhandled) iff it is neither read nor dismissed. */
export function isActiveStory(story: Story): boolean {
  return !story.read_at && !story.dismissed_at;
}

const SHORT_TOPIC_KEYS = {
  ia: "topics.short.ia",
  dev: "topics.short.dev",
  sys: "topics.short.sys",
  secu: "topics.short.secu",
} as const;

type KnownTopicId = keyof typeof SHORT_TOPIC_KEYS;

function isKnownTopicId(id: string): id is KnownTopicId {
  return Object.prototype.hasOwnProperty.call(SHORT_TOPIC_KEYS, id);
}

/** Resolves a concise pill label for a topic using the active i18n catalog. */
export function topicShortLabel(id: string, name: string | undefined, t: TFunction): string {
  if (isKnownTopicId(id)) {
    return t(SHORT_TOPIC_KEYS[id]);
  }
  if (name && name.length <= 14) return name;
  return id ? id.charAt(0).toUpperCase() + id.slice(1) : "";
}

/** Finds the configured display name of a topic, falling back to its ID. */
export function findTopicName(topics: Topic[], id: string): string {
  return topics.find((topic) => topic.id === id)?.name ?? id;
}
