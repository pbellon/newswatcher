import { Suspense, useState } from "react";
import { QueryClientProvider } from "@tanstack/react-query";
import { I18nextProvider } from "react-i18next";
import { BrowserRouter, Route, Routes } from "react-router-dom";
import { AppProvider } from "./app/AppContext";
import { Layout } from "./app/Layout";
import { MetaGate } from "./app/MetaGate";
import { QueryErrorBoundary } from "./app/QueryErrorBoundary";
import { BriefingSkeleton } from "./components/BriefingView";
import { ToastProvider } from "./components/Toast";
import { i18n } from "./i18n";
import { BriefingPage } from "./pages/BriefingPage";
import { ExplorePage } from "./pages/ExplorePage";
import { MemoryPage } from "./pages/MemoryPage";
import { NotFoundPage } from "./pages/NotFoundPage";
import { RunsPage } from "./pages/RunsPage";
import { createQueryClient } from "./queries/queryClient";

export function AppRoutes() {
  return (
    <Routes>
      <Route element={<Layout />}>
        <Route index element={<BriefingPage />} />
        <Route path="editions/:date" element={<BriefingPage />} />
        <Route path="explore" element={<ExplorePage />} />
        <Route path="memory" element={<MemoryPage />} />
        <Route path="runs" element={<RunsPage />} />
        <Route path="*" element={<NotFoundPage />} />
      </Route>
    </Routes>
  );
}

export function App() {
  const [queryClient] = useState(() => createQueryClient());

  return (
    <QueryClientProvider client={queryClient}>
      <I18nextProvider i18n={i18n}>
        <BrowserRouter>
          <ToastProvider>
            <AppProvider>
              <QueryErrorBoundary>
                <Suspense fallback={<BriefingSkeleton />}>
                  <MetaGate fallback={<BriefingSkeleton />}>
                    <AppRoutes />
                  </MetaGate>
                </Suspense>
              </QueryErrorBoundary>
            </AppProvider>
          </ToastProvider>
        </BrowserRouter>
      </I18nextProvider>
    </QueryClientProvider>
  );
}
