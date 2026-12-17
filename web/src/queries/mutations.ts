import { startTransition } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import type { InfiniteData, QueryKey } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api } from "../api/client";
import type { EditionDetail, StoriesResponse, Story, StoryStatePatch } from "../api/types";
import { useToast } from "../components/Toast";
import { translateError } from "../i18n";
import { isActiveStory } from "../lib/stories";
import { queryKeys } from "./keys";

export interface PatchStoryVariables {
  story: Story;
  patch: StoryStatePatch;
  silent?: boolean;
}

export interface MarkEditionReadVariables {
  editionId: number;
  read: boolean;
}

function applyStoryPatchLocally(story: Story, patch: StoryStatePatch, now: string): Story {
  const next: Story = { ...story };
  // `read` and `dismissed` are mutually exclusive (mirrors backend contract).
  if (patch.read === true) {
    next.read_at = story.read_at ?? now;
    next.dismissed_at = null;
  } else if (patch.read === false) {
    next.read_at = null;
  }
  if (patch.dismissed === true) {
    next.dismissed_at = story.dismissed_at ?? now;
    next.read_at = null;
  } else if (patch.dismissed === false) {
    next.dismissed_at = null;
  }
  if (patch.saved !== undefined) {
    next.saved_at = patch.saved ? (story.saved_at ?? now) : null;
  }
  if (patch.viewed) {
    next.first_viewed_at = story.first_viewed_at ?? now;
    next.last_viewed_at = now;
  }
  if (patch.feedback !== undefined) {
    next.feedback = patch.feedback || null;
  }
  if (patch.feedback_reason !== undefined) {
    next.feedback_reason = patch.feedback_reason || null;
  }
  return next;
}

/** Restores only fields touched by the failed patch so concurrent mutations are preserved. */
function rollbackStoryFields(current: Story, previous: Story, patch: StoryStatePatch): Story {
  const next: Story = { ...current };
  if (patch.read !== undefined || patch.dismissed !== undefined) {
    next.read_at = previous.read_at;
    next.dismissed_at = previous.dismissed_at ?? null;
  }
  if (patch.saved !== undefined) next.saved_at = previous.saved_at;
  if (patch.viewed) {
    next.first_viewed_at = previous.first_viewed_at;
    next.last_viewed_at = previous.last_viewed_at;
  }
  if (patch.feedback !== undefined) next.feedback = previous.feedback;
  if (patch.feedback_reason !== undefined) next.feedback_reason = previous.feedback_reason;
  return next;
}

function mapStoryInEdition(
  detail: EditionDetail | null | undefined,
  storyId: number,
  mapper: (story: Story) => Story,
  now: string,
): EditionDetail | null | undefined {
  if (!detail) return detail;
  let changed = false;
  const stories = detail.stories.map((s) => {
    if (s.id !== storyId) return s;
    changed = true;
    return mapper(s);
  });
  if (!changed) return detail;
  const unreadCount = stories.filter(isActiveStory).length;
  const editionReadAt = stories.length > 0 && unreadCount === 0 ? (detail.edition.read_at ?? now) : null;
  return {
    ...detail,
    edition: {
      ...detail.edition,
      unread_count: unreadCount,
      read_at: editionReadAt,
    },
    stories,
  };
}

function mapStoryInInfinite(
  data: InfiniteData<StoriesResponse> | undefined,
  storyId: number,
  mapper: (story: Story) => Story,
): InfiniteData<StoriesResponse> | undefined {
  if (!data) return data;
  let changed = false;
  const pages = data.pages.map((page) => {
    let pageChanged = false;
    const stories = page.stories.map((s) => {
      if (s.id !== storyId) return s;
      pageChanged = true;
      changed = true;
      return mapper(s);
    });
    return pageChanged ? { ...page, stories } : page;
  });
  return changed ? { ...data, pages } : data;
}

/**
 * Optimistically patches a story across every cached edition and infinite story
 * list, rolls back only touched fields on error, and syncs global counters.
 */
export function usePatchStoryMutation(domain: string) {
  const queryClient = useQueryClient();
  const { notify } = useToast();
  const { t } = useTranslation();

  return useMutation({
    mutationFn: async ({ story, patch }: PatchStoryVariables) => {
      if (patch.read === true && patch.dismissed === true) {
        throw new Error("read and dismissed cannot both be true");
      }
      return api.patchStory(story.id, patch);
    },
    onMutate: ({ story, patch }) => {
      const now = new Date().toISOString();
      void queryClient.cancelQueries({ queryKey: queryKeys.editionAll(domain) });
      void queryClient.cancelQueries({ queryKey: queryKeys.storiesAll(domain) });

      startTransition(() => {
        queryClient.setQueriesData<EditionDetail | null>({ queryKey: queryKeys.editionAll(domain) }, (detail) =>
          mapStoryInEdition(detail, story.id, (current) => applyStoryPatchLocally(current, patch, now), now),
        );
        queryClient.setQueriesData<InfiniteData<StoriesResponse>>({ queryKey: queryKeys.storiesAll(domain) }, (data) =>
          mapStoryInInfinite(data, story.id, (current) => applyStoryPatchLocally(current, patch, now)),
        );
      });

      return { story, patch };
    },
    onSuccess: (res, { story }) => {
      if (!res?.story) return;
      const now = new Date().toISOString();
      queryClient.setQueriesData<EditionDetail | null>({ queryKey: queryKeys.editionAll(domain) }, (detail) =>
        mapStoryInEdition(detail, story.id, () => res.story, now),
      );
      queryClient.setQueriesData<InfiniteData<StoriesResponse>>({ queryKey: queryKeys.storiesAll(domain) }, (data) =>
        mapStoryInInfinite(data, story.id, () => res.story),
      );
    },
    onError: (err, { story, patch, silent }) => {
      const now = new Date().toISOString();
      queryClient.setQueriesData<EditionDetail | null>({ queryKey: queryKeys.editionAll(domain) }, (detail) =>
        mapStoryInEdition(detail, story.id, (current) => rollbackStoryFields(current, story, patch), now),
      );
      queryClient.setQueriesData<InfiniteData<StoriesResponse>>({ queryKey: queryKeys.storiesAll(domain) }, (data) =>
        mapStoryInInfinite(data, story.id, (current) => rollbackStoryFields(current, story, patch)),
      );
      if (!silent) {
        notify(t("errors.mutationReverted", { reason: translateError(err, t) }), "error");
      }
    },
    onSettled: (_data, _err, { patch }) => {
      if (patch.read !== undefined || patch.dismissed !== undefined) {
        void queryClient.invalidateQueries({ queryKey: queryKeys.status(domain) });
        void queryClient.invalidateQueries({ queryKey: queryKeys.editions(domain) });
      }
      if (patch.saved !== undefined || patch.viewed || patch.read !== undefined || patch.dismissed !== undefined) {
        void queryClient.invalidateQueries({ queryKey: queryKeys.memoryCounts(domain) });
      }
      if (patch.saved !== undefined || patch.viewed || patch.dismissed !== undefined) {
        void queryClient.invalidateQueries({ queryKey: queryKeys.storiesAll(domain) });
      }
    },
  });
}

/** Optimistically marks an entire edition read (preserving dismissed stories) or restores it. */
export function useMarkEditionReadMutation(domain: string) {
  const queryClient = useQueryClient();
  const { notify } = useToast();
  const { t } = useTranslation();

  return useMutation({
    mutationFn: ({ editionId, read }: MarkEditionReadVariables) => api.markEditionRead(editionId, read),
    onMutate: ({ editionId, read }) => {
      const now = new Date().toISOString();
      void queryClient.cancelQueries({ queryKey: queryKeys.editionAll(domain) });
      void queryClient.cancelQueries({ queryKey: queryKeys.editions(domain) });

      const snapshots = queryClient.getQueriesData<EditionDetail | null>({
        queryKey: queryKeys.editionAll(domain),
      });

      startTransition(() => {
        queryClient.setQueriesData<EditionDetail | null>({ queryKey: queryKeys.editionAll(domain) }, (detail) => {
          if (!detail || detail.edition.id !== editionId) return detail;
          const stories = detail.stories.map((s) =>
            read
              ? s.dismissed_at
                ? s
                : { ...s, read_at: s.read_at ?? now }
              : { ...s, read_at: null, dismissed_at: null },
          );
          return {
            ...detail,
            edition: {
              ...detail.edition,
              read_at: read ? (detail.edition.read_at ?? now) : null,
              unread_count: read ? 0 : stories.length,
            },
            stories,
          };
        });
      });

      return { snapshots } as { snapshots: Array<[QueryKey, EditionDetail | null | undefined]> };
    },
    onSuccess: (res, { editionId, read }) => {
      queryClient.setQueriesData<EditionDetail | null>({ queryKey: queryKeys.editionAll(domain) }, (detail) => {
        if (!detail || detail.edition.id !== editionId) return detail;
        return {
          ...detail,
          edition: {
            ...detail.edition,
            read_at: res.read_at,
            unread_count: res.unread_count,
          },
        };
      });
      notify(read ? t("briefing.toasts.editionRead") : t("briefing.toasts.editionRestored"), "success", {
        key: "triage",
      });
    },
    onError: (err, _vars, ctx) => {
      if (ctx?.snapshots) {
        for (const [key, data] of ctx.snapshots) {
          queryClient.setQueryData(key, data);
        }
      }
      notify(t("errors.editionUpdateFailed", { reason: translateError(err, t) }), "error");
    },
    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.status(domain) });
      void queryClient.invalidateQueries({ queryKey: queryKeys.editions(domain) });
      void queryClient.invalidateQueries({ queryKey: queryKeys.memoryCounts(domain) });
      void queryClient.invalidateQueries({ queryKey: queryKeys.storiesAll(domain) });
    },
  });
}
