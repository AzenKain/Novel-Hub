// @vitest-environment jsdom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { MemoryRouter } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

(
  globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

vi.mock("react-i18next", async (importOriginal) => {
  const actual = await importOriginal<typeof import("react-i18next")>();
  return {
    ...actual,
    useTranslation: () => ({
      t: (_key: string, fallback?: string) => fallback || _key,
      i18n: { language: "en", changeLanguage: vi.fn() },
    }),
  };
});

vi.mock("react-toastify", () => ({
  toast: { success: vi.fn(), error: vi.fn(), info: vi.fn() },
}));

vi.mock("@/stores", async (importOriginal) => {
  const actual = await importOriginal<Record<string, unknown>>();
  return {
    ...actual,
    useAuthStore: (selector?: (s: Record<string, unknown>) => unknown) => {
      const state = {
        user: {
          id: "u1",
          email: "user@example.com",
          full_name: "Test User",
          roles: [{ name: "ADMIN", permissions: ["book_request.create", "book_request.manage", "book.edit"] }],
        },
      };
      return selector ? selector(state) : state;
    },
    useLibraryStore: (selector?: (s: Record<string, unknown>) => unknown) => {
      const state = {
        search: "",
        setSearch: vi.fn(),
        activeNav: "all",
        setActiveNav: vi.fn(),
        activeFacet: null,
        setActiveFacet: vi.fn(),
      };
      return selector ? selector(state) : state;
    },
  };
});

vi.mock("@/hooks", () => ({
  useDebounce: <T,>(v: T) => v,
  useBookRequestsQuery: () => ({
    isLoading: false,
    data: {
      data: [
        {
          id: "req-1",
          user_id: "u1",
          user_name: "Alice",
          title: "VeryLongUnbrokenBookTitleForMobileResponsiveChecks",
          author: "Author Name",
          status: "pending",
          note: "EPUB preferred",
          created_at: "2026-01-01T00:00:00Z",
        },
      ],
    },
  }),
  useCreateBookRequestMutation: () => ({ mutate: vi.fn(), isPending: false }),
  useReviewBookRequestMutation: () => ({ mutate: vi.fn(), isPending: false }),
  useDeleteBookRequestMutation: () => ({ mutate: vi.fn(), isPending: false }),
  useReadAlongLinksQuery: () => ({
    isLoading: false,
    data: [
      {
        id: "link-1",
        ebook_id: "ebook-1",
        ebook_title: "Dune",
        audiobook_id: "audio-1",
        audiobook_title: "Dune Audiobook",
      },
    ],
  }),
  useLinkReadAlongMutation: () => ({ mutate: vi.fn(), isPending: false }),
  useUnlinkReadAlongMutation: () => ({ mutate: vi.fn(), isPending: false }),
  useMediaOverlayQuery: () => ({
    data: {
      has_smil: true,
      audio_url: "/api/v1/reader/ebook-1/asset/audio.mp3",
      segments: [{ id: "s1", fragment_id: "f1", clip_begin_sec: 0, clip_end_sec: 5 }],
    },
  }),
  useAudiobookChaptersQuery: () => ({ data: [] }),
}));

vi.mock("@/hooks/useLibraryQueries", () => ({
  useCollectionMembersQuery: () => ({ isLoading: false, data: [] }),
  useUpsertCollectionMemberMutation: () => ({ mutateAsync: vi.fn() }),
  useRemoveCollectionMemberMutation: () => ({ mutateAsync: vi.fn() }),
}));

vi.mock("@/hooks/useReadListQueries", () => ({
  useReadListMembersQuery: () => ({ isLoading: false, data: [] }),
  useUpsertReadListMemberMutation: () => ({ mutateAsync: vi.fn() }),
  useRemoveReadListMemberMutation: () => ({ mutateAsync: vi.fn() }),
}));

vi.mock("@/hooks/useSettings", () => ({
  usePublicSettings: () => ({ site: { title: "NovelHub", logo: "/logo.svg" } }),
}));

import { ReaderReadAlongBar } from "@/components/reader/ReaderReadAlongBar";
import { ReadAlongCard } from "@/components/book-detail/ReadAlongCard";
import { ClubSharingModal } from "@/components/library/ClubSharingModal";
import { BookRequestsPage } from "@/pages/library/BookRequestsPage";
import { Requests } from "@/pages/admin/Requests";

describe("New Features UI Responsiveness", () => {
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

  function renderWithProviders(ui: React.ReactNode) {
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    act(() => {
      root.render(
        <QueryClientProvider client={qc}>
          <MemoryRouter>{ui}</MemoryRouter>
        </QueryClientProvider>,
      );
    });
  }

  it("ReaderReadAlongBar avoids AudioPlayer bottom bar overlap in audio mode and stacks cleanly on small screens", () => {
    const contentRef = { current: document.createElement("div") };
    const columnsRef = { current: null };

    // Audio mode pill uses top-right positioning clear of AudioPlayer sticky bottom dock
    renderWithProviders(
      <ReaderReadAlongBar
        bookId="audio-1"
        chapterIndex={0}
        totalChapters={3}
        isAudioMode={true}
        contentRef={contentRef}
        columnsRef={columnsRef}
      />,
    );
    const switchWrapper = host.firstElementChild as HTMLElement;
    expect(switchWrapper).toBeTruthy();
    expect(switchWrapper.className).toContain("top-[4.25rem]");
    expect(switchWrapper.className).not.toContain("bottom-4");

    // Expanded eBook mode dock places slider full-width first on mobile and single-row on sm+
    renderWithProviders(
      <ReaderReadAlongBar
        bookId="ebook-1"
        chapterId="ch-1"
        chapterIndex={0}
        totalChapters={3}
        isAudioMode={false}
        contentRef={contentRef}
        columnsRef={columnsRef}
        initialOpen={true}
      />,
    );
    const dock = host.firstElementChild as HTMLElement;
    expect(dock.className).toContain("w-[94vw]");
    expect(dock.className).toContain("sm:flex-nowrap");
    expect(dock.innerHTML).toContain("w-full sm:w-auto sm:flex-1");
  });

  it("ReadAlongCard and ClubSharingModal stack form controls cleanly without overflow on narrow screens", () => {
    renderWithProviders(<ReadAlongCard bookId="ebook-1" hasAudio={false} />);
    const pairedCard = host.querySelector(".sm\\:flex-row");
    expect(pairedCard).toBeTruthy();

    renderWithProviders(
      <ClubSharingModal
        isOpen={true}
        onClose={vi.fn()}
        kind="collection"
        itemId="col-1"
        initialName="Sci-Fi Club"
        onSaveSettings={vi.fn()}
      />,
    );
    const modalBox = host.querySelector(".modal-box") as HTMLElement;
    expect(modalBox.className).toContain("w-[95vw]");
    expect(modalBox.className).toContain("max-h-[90dvh]");
    expect(modalBox.className).toContain("overflow-y-auto");
  });

  it("BookRequestsPage and Admin Requests expose responsive mobile and desktop layouts", () => {
    renderWithProviders(<BookRequestsPage />);
    expect(host.querySelector(".lg\\:grid-cols-12")).toBeTruthy();
    expect(host.querySelector(".sm\\:flex-row")).toBeTruthy();

    renderWithProviders(<Requests />);
    // Mobile card layout (< sm) + Desktop table layout (>= sm)
    expect(host.querySelector(".sm\\:hidden")).toBeTruthy();
    expect(host.querySelector(".hidden.sm\\:block table")).toBeTruthy();
    expect(host.querySelector("header")?.className).toContain("px-4");
  });
});
