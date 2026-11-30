import React from "react";

import { QuoteCardModal } from "@/components/common";
import { getMediaUrl } from "@/config/api";
import type { ReaderOverlaysProps } from "@/types";
import { ReaderInBookSearch } from "./ReaderInBookSearch";
import { ReaderSelectionToolbar } from "./ReaderSelectionToolbar";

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
