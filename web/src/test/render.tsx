import { Suspense } from "react";
import type { ReactElement } from "react";
import { QueryClientProvider } from "@tanstack/react-query";
import type { QueryClient } from "@tanstack/react-query";
import { render } from "@testing-library/react";
import { I18nextProvider } from "react-i18next";
import { MemoryRouter } from "react-router-dom";
import { AppRoutes } from "../App";
import { AppProvider } from "../app/AppContext";
import { MetaGate } from "../app/MetaGate";
import { QueryErrorBoundary } from "../app/QueryErrorBoundary";
import { ToastProvider } from "../components/Toast";
import { createI18nInstance } from "../i18n";
import type { SupportedLanguage } from "../i18n";
import { createQueryClient } from "../queries/queryClient";

export interface RenderWithProvidersOptions {
  route?: string;
  locale?: SupportedLanguage;
  queryClient?: QueryClient;
}

/** Renders a component or page inside isolated QueryClient, i18next, Router, Toast, and App providers. */
export function renderWithProviders(
  ui: ReactElement,
  { route = "/", locale = "en", queryClient }: RenderWithProvidersOptions = {},
) {
  const client = queryClient ?? createQueryClient({ queries: { retry: false, gcTime: Infinity } });
  const i18nInstance = createI18nInstance(locale);

  const result = render(
    <QueryClientProvider client={client}>
      <I18nextProvider i18n={i18nInstance}>
        <MemoryRouter initialEntries={[route]}>
          <ToastProvider>
            <AppProvider>
              <QueryErrorBoundary>
                <Suspense fallback={<div data-testid="meta-loading" />}>
                  <MetaGate fallback={<div data-testid="meta-syncing" />}>{ui}</MetaGate>
                </Suspense>
              </QueryErrorBoundary>
            </AppProvider>
          </ToastProvider>
        </MemoryRouter>
      </I18nextProvider>
    </QueryClientProvider>,
  );

  return { ...result, queryClient: client, i18n: i18nInstance };
}

/** Renders the full application routes inside isolated test providers. */
export function renderApp(options: RenderWithProvidersOptions = {}) {
  return renderWithProviders(<AppRoutes />, options);
}

/** Minimal provider wrapper for pure presentational unit tests (zero QueryClient, zero network). */
export function renderWithI18n(ui: ReactElement, { locale = "en" }: { locale?: SupportedLanguage } = {}) {
  const i18nInstance = createI18nInstance(locale);
  const result = render(<I18nextProvider i18n={i18nInstance}>{ui}</I18nextProvider>);
  return { ...result, i18n: i18nInstance };
}
