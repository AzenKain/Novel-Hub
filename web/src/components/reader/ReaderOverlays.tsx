import React, { Suspense } from "react";

import { getMediaUrl } from "@/config/api";
import type { ReaderOverlaysProps } from "@/types";
import { ReaderInBookSearch } from "./ReaderInBookSearch";
import { ReaderSelectionToolbar } from "./ReaderSelectionToolbar";

const QuoteCardModal = React.lazy(() =>
  import("@/components/common/QuoteCardModal").then((m) => ({
    default: m.QuoteCardModal,
  })),
);

/**
 * Renders floating reader overlays: text selection toolbar, quote card share modal,
 * and in-book search popup.
 */
export const ReaderOverlays: React.FC<ReaderOverlaysProps> = ({
  t,
  book,
  bookId,
  currentChapter,
  selectionRange,
  toolbarPos,
  ttsSupported,
  selectedText,
  allowHighlights,
  onReadSelection,
  onReadFromHere,
  onCopyText,
  onHighlight,
  quoteModalOpen,
  quoteModalText,
  quoteModalImageUrl,
  onOpenQuoteCard,
  onCloseQuoteModal,
  searchOpen,
  searchQuery,
  setSearchQuery,
  searchResults,
  setSearchResults,
  searchSearched,
  setSearchSearched,
  onCloseSearch,
  onSelectSearchResult,
}) => (
  <>
    {selectionRange && (
      <ReaderSelectionToolbar
        t={t}
        toolbarPos={toolbarPos}
        isSupported={ttsSupported}
        selectedText={selectedText}
        onReadSelection={onReadSelection}
        onReadFromHere={onReadFromHere}
        onCopyText={onCopyText}
        onHighlight={allowHighlights ? onHighlight : undefined}
        onOpenQuoteCard={(text) => {
          const txt = (text || selectedText).trim();
          if (txt) {
            onOpenQuoteCard(txt);
          }
        }}
      />
    )}

    {quoteModalOpen && (
      <Suspense fallback={null}>
        <QuoteCardModal
          open={quoteModalOpen}
          quote={quoteModalText}
          imageUrl={quoteModalImageUrl}
          bookTitle={book?.title}
          bookAuthor={book?.author_name}
          bookCover={book?.cover_url ? getMediaUrl(book.cover_url) : undefined}
          chapterTitle={currentChapter?.title}
          onClose={onCloseQuoteModal}
        />
      </Suspense>
    )}

    {searchOpen && bookId && (
      <div className="fixed top-16 right-6 z-50 animate-fade-in">
        <ReaderInBookSearch
          book_id={bookId}
          query={searchQuery}
          setQuery={setSearchQuery}
          results={searchResults}
          setResults={setSearchResults}
          searched={searchSearched}
          setSearched={setSearchSearched}
          onClose={onCloseSearch}
          onSelectResult={onSelectSearchResult}
        />
      </div>
    )}
  </>
);
