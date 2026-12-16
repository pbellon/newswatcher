import { BrowserRouter, Route, Routes } from "react-router-dom";
import { AppProvider } from "./app/AppContext";
import { Layout } from "./components/Layout";
import { ToastProvider } from "./components/Toast";
import { BriefingPage } from "./pages/BriefingPage";
import { ExplorePage } from "./pages/ExplorePage";
import { MemoryPage } from "./pages/MemoryPage";
import { NotFoundPage } from "./pages/NotFoundPage";
import { RunsPage } from "./pages/RunsPage";

export function App() {
  return (
    <BrowserRouter>
      <ToastProvider>
        <AppProvider>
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
        </AppProvider>
      </ToastProvider>
    </BrowserRouter>
  );
}
