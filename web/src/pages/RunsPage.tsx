import { Suspense, ViewTransition, useCallback } from "react";
import { useIsFetching, useQueryClient, useSuspenseQuery } from "@tanstack/react-query";
import { Trans, useTranslation } from "react-i18next";
import { QueryErrorBoundary } from "../app/QueryErrorBoundary";
import { Button } from "../components/Button";
import { IconRefresh } from "../components/Icons";
import { PageHeader } from "../components/PageHeader";
import { RunsOverview, RunsSkeleton, isMorningRunMissing } from "../components/RunsOverview";
import { RunsTable } from "../components/RunsTable";
import styles from "../components/RunsView.module.css";
import { StaleRegion } from "../components/StaleRegion";
import { EmptyState } from "../components/States";
import { useInstanceConfig } from "../queries/hooks";
import { queryKeys } from "../queries/keys";
import { runsQueryOptions } from "../queries/options";

function RunsContent() {
  const { t } = useTranslation();
  const { domain, locale, timeZone } = useInstanceConfig();
  const { data, isFetching } = useSuspenseQuery(runsQueryOptions(domain.id, 30));

  const list = data.runs ?? [];
  const latest = list[0];

  if (list.length === 0) {
    return (
      <StaleRegion stale={isFetching}>
        <EmptyState title={t("runs.empty.title")}>
          <Trans i18nKey="runs.empty.body" components={[<code key="cmd" />]} />
        </EmptyState>
      </StaleRegion>
    );
  }

  return (
    <StaleRegion stale={isFetching}>
      {latest ? (
        <RunsOverview
          latest={latest}
          missingToday={isMorningRunMissing(latest, timeZone)}
          locale={locale}
          timeZone={timeZone}
        />
      ) : null}
      <RunsTable runs={list} locale={locale} timeZone={timeZone} />
    </StaleRegion>
  );
}

/** Collection runs health dashboard. */
export function RunsPage() {
  const { t } = useTranslation();
  const { domain, timeZone } = useInstanceConfig();
  const queryClient = useQueryClient();
  const isFetching = useIsFetching({ queryKey: queryKeys.runs(domain.id) }) > 0;

  const onRefresh = useCallback(() => {
    void queryClient.refetchQueries({ queryKey: queryKeys.runs(domain.id) });
  }, [queryClient, domain.id]);

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow={t("runs.eyebrow")}
        title={t("runs.title")}
        subtitle={t("runs.subtitle", { timeZone })}
        aside={
          <Button
            variant="secondary"
            size="sm"
            icon={<IconRefresh size={14} />}
            onClick={onRefresh}
            disabled={isFetching}
          >
            {t("runs.refresh")}
          </Button>
        }
      />

      <QueryErrorBoundary title={t("runs.loadErrorTitle")}>
        <ViewTransition>
          <Suspense fallback={<RunsSkeleton />}>
            <RunsContent />
          </Suspense>
        </ViewTransition>
      </QueryErrorBoundary>
    </div>
  );
}
