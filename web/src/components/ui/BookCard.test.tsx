// @vitest-environment jsdom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { MemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Book } from "@/types";
import { BookCard } from "./BookCard";

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (_key: string, fallback?: string) => fallback || _key,
  }),
}));

const sampleBook: Book = {
  id: "book-1",
  title: "Test Novel Title",
  author_name: "Author Name",
  cover_url: "/covers/book-1.webp",
  metadata_json: JSON.stringify({ series: "Test Series" }),
  files: [{ id: "f1", format: "epub", size_bytes: 1024 }],
} as Book;

describe("BookCard", () => {
  let host: HTMLDivElement;
  let root: Root;

  beforeEach(() => {
    host = document.createElement("div");
    document.body.appendChild(host);
    root = createRoot(host);
  });

  afterEach(() => {
    act(() => {
      root.unmount();
    });
    host.remove();
  });

  it("triggers onClick once for single clicks on cover figure, title button, and empty card body with pointer cursor", () => {
    const onClick = vi.fn();

    act(() => {
      root.render(
        <MemoryRouter>
          <BookCard book={sampleBook} onClick={onClick} />
        </MemoryRouter>,
      );
    });

    const article = host.querySelector("article");
    const figure = host.querySelector("figure");
    const titleButton = host.querySelector("button[type='button']");
    expect(article).not.toBeNull();
    expect(figure).not.toBeNull();
    expect(titleButton).not.toBeNull();

    const bodyContainer = titleButton!.parentElement!;
    expect(bodyContainer.className).toContain("static");
    expect(bodyContainer.className).not.toContain("card-body");

    expect(article!.className).toContain("cursor-pointer");
    expect(figure!.className).toContain("cursor-pointer");
    expect(titleButton!.className).toContain("cursor-pointer");
    expect(titleButton!.className).not.toContain("after:inset-0");

    act(() => {
      figure!.dispatchEvent(new MouseEvent("click", { bubbles: true }));
    });
    expect(onClick).toHaveBeenCalledTimes(1);
    expect(onClick).toHaveBeenLastCalledWith(sampleBook);

    act(() => {
      titleButton!.dispatchEvent(new MouseEvent("click", { bubbles: true }));
    });
    expect(onClick).toHaveBeenCalledTimes(2);
    expect(onClick).toHaveBeenLastCalledWith(sampleBook);

    act(() => {
      bodyContainer.dispatchEvent(new MouseEvent("click", { bubbles: true }));
    });
    expect(onClick).toHaveBeenCalledTimes(3);
    expect(onClick).toHaveBeenLastCalledWith(sampleBook);
  });

  it("keeps checkbox and metadata links clickable without triggering onClick", () => {
    const onClick = vi.fn();
    const onSelectToggle = vi.fn();

    act(() => {
      root.render(
        <MemoryRouter>
          <BookCard
            book={sampleBook}
            onClick={onClick}
            selected={false}
            onSelectToggle={onSelectToggle}
          />
        </MemoryRouter>,
      );
    });

    const checkbox = host.querySelector("button[role='checkbox']");
    const links = Array.from(host.querySelectorAll("a"));
    expect(checkbox).not.toBeNull();
    expect(checkbox!.className).toContain("cursor-pointer");
    expect(links.length).toBe(2);

    for (const link of links) {
      expect(link.className).toContain("cursor-pointer");
      act(() => {
        link.dispatchEvent(new MouseEvent("click", { bubbles: true }));
      });
    }

    act(() => {
      checkbox!.dispatchEvent(new MouseEvent("click", { bubbles: true }));
    });

    expect(onSelectToggle).toHaveBeenCalledTimes(1);
    expect(onSelectToggle).toHaveBeenCalledWith(sampleBook);
    expect(onClick).not.toHaveBeenCalled();
  });
});
