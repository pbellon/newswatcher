import "@testing-library/jest-dom/vitest";
import { cleanup } from "@testing-library/react";
import { afterAll, afterEach, beforeAll, vi } from "vitest";
import { resetMockStore } from "./msw/handlers";
import { server } from "./msw/server";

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
