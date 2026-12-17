import { Suspense, ViewTransition, useCallback, useTransition } from "react";
import { useQuery, useQueryClient, useSuspenseQuery } from "@tanstack/react-query";
import { Trans, useTranslation } from "react-i18next";
import { Link, useNavigate, useParams, useSearchParams } from "react-router-dom";
import type { Edition, EditionDetail, Story, StoryStatePatch } from "../api/types";
import { QueryErrorBoundary } from "../app/QueryErrorBoundary";
import { BriefingSkeleton, BriefingView } from "../components/BriefingView";
import styles from "../components/BriefingView.module.css";
import { IconSparkle } from "../components/Icons";
import { EmptyState } from "../components/States";
import type { StoryPatchFn } from "../components/StoryCard";
import { useToast } from "../components/Toast";
import { formatLongDate } from "../lib/format";
import { isActiveStory } from "../lib/stories";
import { useInstanceConfig } from "../queries/hooks";
import { queryKeys } from "../queries/keys";
import { useMarkEditionReadMutation, usePatchStoryMutation } from "../queries/mutations";
import { editionQueryOptions, editionsQueryOptions } from "../queries/options";

interface BriefingContentProps {
  date?: string;
  topic: string;
  editions: Edition[];
  isNavigating: boolean;
  onSelectTopic: (topic: string) => void;
  onSelectDate: (date: string) => void;
}

function BriefingContent({ date, topic, editions, isNavigating, onSelectTopic, onSelectDate }: BriefingContentProps) {
  const { t } = useTranslation();
  const { domain, locale, timeZone } = useInstanceConfig();
  const { notify } = useToast();
  const queryClient = useQueryClient();

  const { data: detail, isFetching } = useSuspenseQuery(editionQueryOptions(domain.id, date));
  const patchMutation = usePatchStoryMutation(domain.id);
  const markAllMutation = useMarkEditionReadMutation(domain.id);

  const onRestorePatch = useCallback<StoryPatchFn>(
    (story, patch, options) => {
      patchMutation.mutate({ story, patch, silent: options?.silent });
    },
    [patchMutation],
  );

  const onTriage = useCallback<StoryPatchFn>(
    (story, patch, options) => {
      const wasActive = isActiveStory(story);
      patchMutation.mutate(
        { story, patch, silent: options?.silent },
        {
          onSuccess: () => {
            if (!wasActive || (patch.read !== true && patch.dismissed !== true)) return;
            const undo: StoryStatePatch = patch.read ? { read: false } : { dismissed: false };
            const short = story.title.length > 52 ? `${story.title.slice(0, 50).trimEnd()}…` : story.title;
            notify(
              patch.read
                ? t("briefing.toasts.markedRead", { title: short })
                : t("briefing.toasts.dismissed", { title: short }),
              "info",
              {
                key: "triage",
                action: {
                  label: t("briefing.toasts.undo"),
                  onClick: () => {
                    const cached = queryClient.getQueryData<EditionDetail | null>(queryKeys.edition(domain.id, date));
                    const current: Story = cached?.stories.find((s) => s.id === story.id) ?? story;
                    patchMutation.mutate({ story: current, patch: undo });
                  },
                },
              },
            );
          },
        },
      );
    },
    [patchMutation, notify, t, queryClient, domain.id, date],
  );

  const onCopyError = useCallback(() => {
    notify(t("errors.clipboardDenied"), "error");
  }, [notify, t]);

  if (!detail) {
    return (
      <div className={styles.page}>
        {date ? (
          <EmptyState
            title={t("briefing.empty.missingDateTitle", {
              date: formatLongDate(date, locale).toLocaleLowerCase(locale),
            })}
            action={
              <Link to="/" className={styles.linkButton}>
                {t("briefing.empty.backToLatest")}
              </Link>
            }
          >
            {t("briefing.empty.missingDateBody")}
          </EmptyState>
        ) : (
          <EmptyState title={t("briefing.empty.noEditionsTitle")} icon={<IconSparkle size={22} />}>
            <p>
              <Trans i18nKey="briefing.empty.noEditionsBody" components={[<code key="cmd" />]} />
            </p>
          </EmptyState>
        )}
      </div>
    );
  }

  return (
    <BriefingView
      edition={detail.edition}
      stories={detail.stories ?? []}
      editions={editions}
      prevDate={detail.prev_date}
      nextDate={detail.next_date}
      domainName={domain.name}
      topics={domain.topics}
      locale={locale}
      timeZone={timeZone}
      topic={topic}
      stale={isNavigating || isFetching}
      marking={markAllMutation.isPending}
      onSelectTopic={onSelectTopic}
      onSelectDate={onSelectDate}
      onMarkAll={(read) => markAllMutation.mutate({ editionId: detail.edition.id, read })}
      onTriage={onTriage}
      onRestorePatch={onRestorePatch}
      onCopyError={onCopyError}
    />
  );
}

export function BriefingPage() {
  const { date } = useParams<{ date: string }>();
  const [searchParams, setSearchParams] = useSearchParams();
  const navigate = useNavigate();
  const { t } = useTranslation();
  const { domain } = useInstanceConfig();
  const [isNavigating, startNavTransition] = useTransition();

  const topic = searchParams.get("topic") ?? "";

  // Fetch edition list in parallel with the active edition to avoid waterfalls.
  const editionsQuery = useQuery(editionsQueryOptions(domain.id, 30));

  const onSelectTopic = useCallback(
    (nextTopic: string) => {
      const next = new URLSearchParams(searchParams);
      if (nextTopic) next.set("topic", nextTopic);
      else next.delete("topic");
      setSearchParams(next, { replace: true });
    },
    [searchParams, setSearchParams],
  );

  const onSelectDate = useCallback(
    (nextDate: string) => {
      const qs = searchParams.toString();
      startNavTransition(() => {
        navigate(`/editions/${nextDate}${qs ? `?${qs}` : ""}`);
      });
    },
    [navigate, searchParams],
  );

  return (
    <QueryErrorBoundary title={t("briefing.loadErrorTitle")} resetKey={date ?? "latest"} className={styles.page}>
      <ViewTransition>
        <Suspense fallback={<BriefingSkeleton />}>
          <BriefingContent
            date={date}
            topic={topic}
            editions={editionsQuery.data?.editions ?? []}
            isNavigating={isNavigating}
            onSelectTopic={onSelectTopic}
            onSelectDate={onSelectDate}
          />
        </Suspense>
      </ViewTransition>
    </QueryErrorBoundary>
  );
}
