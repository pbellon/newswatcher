import { useCallback } from "react";
import { api, errorMessage } from "../api/client";
import type { Story, StoryStatePatch } from "../api/types";
import { useApp } from "../app/AppContext";
import { useToast } from "../components/Toast";

type StoriesUpdater = (fn: (stories: Story[]) => Story[]) => void;

/** Sujet encore « à traiter » : ni lu, ni ignoré. */
export function isActiveStory(s: Story): boolean {
  return !s.read_at && !s.dismissed_at;
}

function applyLocally(s: Story, patch: StoryStatePatch, now: string): Story {
  const next: Story = { ...s };
  // Lu et Ignoré sont mutuellement exclusifs (miroir du backend).
  if (patch.read === true) {
    next.read_at = s.read_at ?? now;
    next.dismissed_at = null;
  } else if (patch.read === false) {
    next.read_at = null;
  }
  if (patch.dismissed === true) {
    next.dismissed_at = s.dismissed_at ?? now;
    next.read_at = null;
  } else if (patch.dismissed === false) {
    next.dismissed_at = null;
  }
  if (patch.saved !== undefined) next.saved_at = patch.saved ? (s.saved_at ?? now) : null;
  if (patch.viewed) {
    next.first_viewed_at = s.first_viewed_at ?? now;
    next.last_viewed_at = now;
  }
  if (patch.feedback !== undefined) next.feedback = patch.feedback || null;
  if (patch.feedback_reason !== undefined) next.feedback_reason = patch.feedback_reason || null;
  return next;
}

/** Restaure uniquement les champs touchés par le patch (pas d'écrasement concurrent). */
function rollback(current: Story, previous: Story, patch: StoryStatePatch): Story {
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

/**
 * Mises à jour d'état d'un sujet (lu / ignoré / vu / à creuser) avec UI
 * optimiste et rollback en cas d'erreur réseau ou serveur.
 */
export function useStoryActions(update: StoriesUpdater) {
  const { refreshStatus } = useApp();
  const { notify } = useToast();

  return useCallback(
    async (story: Story, patch: StoryStatePatch, options: { silent?: boolean } = {}) => {
      if (patch.read === true && patch.dismissed === true) {
        throw new Error("read et dismissed ne peuvent pas être activés ensemble");
      }
      const now = new Date().toISOString();
      const replace = (fn: (s: Story) => Story) =>
        update((stories) => stories.map((s) => (s.id === story.id ? fn(s) : s)));

      replace((s) => applyLocally(s, patch, now));
      try {
        const res = await api.patchStory(story.id, patch);
        if (res?.story) replace(() => res.story);
        if (patch.read !== undefined || patch.dismissed !== undefined) refreshStatus();
        return true;
      } catch (err) {
        replace((s) => rollback(s, story, patch));
        if (!options.silent) notify(`Modification annulée : ${errorMessage(err)}`, "error");
        return false;
      }
    },
    [update, refreshStatus, notify],
  );
}
