import { afterEach, describe, expect, it } from "vitest";
import {
  normalizeBasePath,
  stripBasePath,
  withBasePath,
} from "./basePath";

describe("basePath utilities", () => {
  const orig = window.__NOVELHUB_BASE_PATH__;
  afterEach(() => {
    window.__NOVELHUB_BASE_PATH__ = orig;
  });

  it("normalizes empty, root, and subpath strings", () => {
    expect(normalizeBasePath("")).toBe("");
    expect(normalizeBasePath("/")).toBe("");
    expect(normalizeBasePath("novelhub")).toBe("/novelhub");
    expect(normalizeBasePath("/novelhub/")).toBe("/novelhub");
    expect(normalizeBasePath("/apps/novelhub/")).toBe("/apps/novelhub");
  });

  it("prefixes and strips paths cleanly without external distortion", () => {
    expect(withBasePath("https://example.com/a")).toBe("https://example.com/a");
    expect(withBasePath("blob:123")).toBe("blob:123");
    expect(stripBasePath("/api/v1/books")).toBe("/api/v1/books");
  });
});
