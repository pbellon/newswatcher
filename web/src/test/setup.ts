import "@testing-library/jest-dom/vitest";
import { cleanup, configure } from "@testing-library/react";
import { afterAll, afterEach, beforeAll, vi } from "vitest";
import { resetMockStore } from "./msw/handlers";
import { server } from "./msw/server";

// Allow slower Nix build hosts enough headroom for initial jsdom + MSW renders.
configure({ asyncUtilTimeout: 5000 });

// jsdom does not implement window.scrollTo.
Object.defineProperty(window, "scrollTo", {
  value: vi.fn<() => void>(),
  writable: true,
});

beforeAll(() => {
  server.listen({ onUnhandledFrame: "error" });
});

afterEach(() => {
  cleanup();
  server.resetHandlers();
  resetMockStore();
});

afterAll(() => {
  server.close();
});
