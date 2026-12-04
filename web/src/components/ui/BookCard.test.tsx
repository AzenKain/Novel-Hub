// @vitest-environment jsdom
import React, { act } from "react";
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

function withMockedImageMetrics(
  complete: boolean,
  naturalWidth: number,
  run: () => void,
) {
  const completeDesc = Object.getOwnPropertyDescriptor(
    HTMLImageElement.prototype,
    "complete",
  );
  const naturalWidthDesc = Object.getOwnPropertyDescriptor(
    HTMLImageElement.prototype,
    "naturalWidth",
  );

  Object.defineProperty(HTMLImageElement.prototype, "complete", {
    configurable: true,
    get: () => complete,
  });
  Object.defineProperty(HTMLImageElement.prototype, "naturalWidth", {
    configurable: true,
    get: () => naturalWidth,
  });

  try {
    run();
  } finally {
    if (completeDesc) {
      Object.defineProperty(
        HTMLImageElement.prototype,
        "complete",
        completeDesc,
      );
    }
    if (naturalWidthDesc) {
      Object.defineProperty(
        HTMLImageElement.prototype,
        "naturalWidth",
        naturalWidthDesc,
      );
    }
  }
}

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

  it("shows cover immediately when cached image is already complete on mount with priority=false", () => {
    withMockedImageMetrics(true, 200, () => {
      act(() => {
        root.render(
          <MemoryRouter>
            <BookCard book={sampleBook} onClick={vi.fn()} priority={false} />
          </MemoryRouter>,
        );
      });

      const img = host.querySelector("figure img") as HTMLImageElement | null;
      expect(img).not.toBeNull();
      expect(img!.className).toContain("opacity-100");
      expect(img!.className).not.toContain("opacity-0");
    });
  });

  it("shows cover after unmount and remount when image returns from cache", () => {
    act(() => {
      root.render(
        <MemoryRouter>
          <BookCard book={sampleBook} onClick={vi.fn()} priority={false} />
        </MemoryRouter>,
      );
    });

    act(() => {
      root.render(<MemoryRouter>{null}</MemoryRouter>);
    });

    withMockedImageMetrics(true, 200, () => {
      act(() => {
        root.render(
          <MemoryRouter>
            <BookCard book={sampleBook} onClick={vi.fn()} priority={false} />
          </MemoryRouter>,
        );
      });

      const img = host.querySelector("figure img") as HTMLImageElement | null;
      expect(img).not.toBeNull();
      expect(img!.className).toContain("opacity-100");
      expect(img!.className).not.toContain("opacity-0");
    });
  });

  it("keeps cover visible after onLoad even inside React.StrictMode remount/re-effects", () => {
    act(() => {
      root.render(
        <React.StrictMode>
          <MemoryRouter>
            <BookCard book={sampleBook} onClick={vi.fn()} priority={false} />
          </MemoryRouter>
        </React.StrictMode>,
      );
    });

    const img = host.querySelector("figure img") as HTMLImageElement | null;
    expect(img).not.toBeNull();
    expect(img!.className).toContain("opacity-0");

    act(() => {
      img!.dispatchEvent(new Event("load"));
    });

    expect(img!.className).toContain("opacity-100");
    expect(img!.className).not.toContain("opacity-0");
  });

  it("keeps cover visible when priority flips from true to false after load", () => {
    const onClick = vi.fn();

    act(() => {
      root.render(
        <MemoryRouter>
          <BookCard book={sampleBook} onClick={onClick} priority={true} />
        </MemoryRouter>,
      );
    });

    const img = host.querySelector("figure img") as HTMLImageElement | null;
    expect(img).not.toBeNull();
    expect(img!.className).toContain("opacity-100");

    act(() => {
      img!.dispatchEvent(new Event("load"));
    });

    act(() => {
      root.render(
        <MemoryRouter>
          <BookCard book={sampleBook} onClick={onClick} priority={false} />
        </MemoryRouter>,
      );
    });

    expect(img!.className).toContain("opacity-100");
  });

  it("falls back on image error and retries when cover_url or updated_at changes", () => {
    const onClick = vi.fn();

    act(() => {
      root.render(
        <MemoryRouter>
          <BookCard book={sampleBook} onClick={onClick} priority={false} />
        </MemoryRouter>,
      );
    });

    const firstImg = host.querySelector("figure img") as HTMLImageElement | null;
    expect(firstImg).not.toBeNull();

    act(() => {
      firstImg!.dispatchEvent(new Event("error"));
    });

    expect(host.querySelector("figure img")).toBeNull();
    expect(host.querySelector("figure")!.textContent).toContain(
      sampleBook.title,
    );

    const updatedBook: Book = {
      ...sampleBook,
      updated_at: "2026-12-04T12:00:00Z",
    };

    act(() => {
      root.render(
        <MemoryRouter>
          <BookCard book={updatedBook} onClick={onClick} priority={false} />
        </MemoryRouter>,
      );
    });

    const retriedImg = host.querySelector(
      "figure img",
    ) as HTMLImageElement | null;
    expect(retriedImg).not.toBeNull();
    expect(retriedImg!.className).toContain("opacity-0");

    act(() => {
      retriedImg!.dispatchEvent(new Event("load"));
    });

    expect(retriedImg!.className).toContain("opacity-100");
  });

  it("does not mark cover loaded or failed when complete=true and naturalWidth=0 before load/error", () => {
    withMockedImageMetrics(true, 0, () => {
      act(() => {
        root.render(
          <MemoryRouter>
            <BookCard book={sampleBook} onClick={vi.fn()} priority={false} />
          </MemoryRouter>,
        );
      });

      const img = host.querySelector("figure img") as HTMLImageElement | null;
      expect(img).not.toBeNull();
      expect(img!.className).toContain("opacity-0");
    });
  });
});
