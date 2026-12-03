import { BookCard } from "@/components/ui/BookCard";
import { API_BASE, getMediaUrl } from "@/config/api";
import { BOOK_FILE_ACCEPT } from "@/constants";
import {
  useBooksQuery,
  useCalibreImportMutation,
  useCreateLibraryMutation,
  useDebounce,
  useDeleteLibraryMutation,
  useDocumentTitle,
  useLibrariesQuery,
  useUpdateLibraryMutation,
} from "@/hooks";
import {
  fileNameFromPath,
  formatFileSize,
  parseMetadata,
} from "@/lib/bookDetail";
import {
  useAuthStore,
  useBookAdminStore,
  useDownloadManagerStore,
} from "@/stores";
import {
  isConvertibleBookFile,
  type Book,
  type BookFile,
} from "@/types";
import { hasPermission } from "@/utils/permission";
import {
  BookOpen,
  DatabaseBackup,
  Edit3,
  Eye,
  FilePlus2,
  FileText,
  Globe,
  Image as ImageIcon,
  LayoutGrid,
  Link as LinkIcon,
  List,
  Loader2,
  RefreshCw,
  Save,
  Search,
  Trash2,
  Upload,
  AudioLines,
  Layers,
  Plus,
  Download,
  Library,
  Stethoscope,
  X,
} from "lucide-react";
import { useQueryClient } from "@tanstack/react-query";
import React, { Suspense, useEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router-dom";
import { toast } from "react-toastify";
import { useShallow } from "zustand/react/shallow";

const BookActionModal = React.lazy(() =>
  import("@/components/admin/books/BookActionModal").then((m) => ({
    default: m.BookActionModal,
  })),
);
const CalibreImportModal = React.lazy(() =>
  import("@/components/admin/books/CalibreImportModal").then((m) => ({
    default: m.CalibreImportModal,
  })),
);
const DeleteConfirmModal = React.lazy(() =>
  import("@/components/admin/books/DeleteConfirmModal").then((m) => ({
    default: m.DeleteConfirmModal,
  })),
);
const ManageLibrariesModal = React.lazy(() =>
  import("@/components/admin/books/ManageLibrariesModal").then((m) => ({
    default: m.ManageLibrariesModal,
  })),
);
const UploadBooksModal = React.lazy(() =>
  import("@/components/admin/books/UploadBooksModal").then((m) => ({
    default: m.UploadBooksModal,
  })),
);
const ConvertBookModal = React.lazy(() =>
  import("@/components/admin/books/ConvertBookModal").then((m) => ({
    default: m.ConvertBookModal,
  })),
);
const MergeAudiobookModal = React.lazy(() =>
  import("@/components/admin/books/MergeAudiobookModal").then((m) => ({
    default: m.MergeAudiobookModal,
  })),
);
const BulkConvertModal = React.lazy(() =>
  import("@/components/admin/books/BulkConvertModal").then((m) => ({
    default: m.BulkConvertModal,
  })),
);
const BulkEditMetadataModal = React.lazy(() =>
  import("@/components/admin/books/BulkEditMetadataModal").then((m) => ({
    default: m.BulkEditMetadataModal,
  })),
);
const BookDoctorModal = React.lazy(() =>
  import("@/components/admin/books/BookDoctorModal").then((m) => ({
    default: m.BookDoctorModal,
  })),
);
const BulkDeleteModal = React.lazy(() =>
  import("@/components/library/BulkOperationModals").then((m) => ({
    default: m.BulkDeleteModal,
  })),
);

const MERGEABLE_FORMATS = new Set([
  "m4a",
  "m4b",
  "mp3",
  "flac",
  "ogg",
  "wav",
  "aac",
]);

export function Books() {
  const { t } = useTranslation();
  useDocumentTitle(t("admin.books", "Books"));
  const queryClient = useQueryClient();
  const store = useBookAdminStore(
    useShallow((state) => ({
      search: state.search,
      selectedLibraryId: state.selectedLibraryId,
      editingBook: state.editingBook,
      formData: state.formData,
      submitting: state.submitting,
      bookFiles: state.bookFiles,
      uploadingBookFiles: state.uploadingBookFiles,
      coverTab: state.coverTab,
      epubImages: state.epubImages,
      loadingImages: state.loadingImages,
      linkUrl: state.linkUrl,
      coverPreview: state.coverPreview,
      pendingCover: state.pendingCover,
      searchSource: state.searchSource,
      onlineSearchQuery: state.onlineSearchQuery,
      searching: state.searching,
      searchResults: state.searchResults,
      showUploadModal: state.showUploadModal,
      uploadLibraryId: state.uploadLibraryId,
      uploading: state.uploading,
      showLibraryModal: state.showLibraryModal,
      newLibraryName: state.newLibraryName,
      bookToDelete: state.bookToDelete,
      libraryToDelete: state.libraryToDelete,
      setSearch: state.setSearch,
      setSelectedLibraryId: state.setSelectedLibraryId,
      setSearchSource: state.setSearchSource,
      setOnlineSearchQuery: state.setOnlineSearchQuery,
      setCoverTab: state.setCoverTab,
      setLinkUrl: state.setLinkUrl,
      setFormData: state.setFormData,
      setShowUploadModal: state.setShowUploadModal,
      setUploadLibraryId: state.setUploadLibraryId,
      setShowLibraryModal: state.setShowLibraryModal,
      setNewLibraryName: state.setNewLibraryName,
      setEditingBook: state.setEditingBook,
      setSearchResults: state.setSearchResults,
      setBookToDelete: state.setBookToDelete,
      setLibraryToDelete: state.setLibraryToDelete,
      openEditModal: state.openEditModal,
      handleSearchOnline: state.handleSearchOnline,
      handleSelectResult: state.handleSelectResult,
      handleSelectEpubImage: state.handleSelectEpubImage,
      handleImageUpload: state.handleImageUpload,
      handleLinkUpload: state.handleLinkUpload,
      handleEditSubmit: state.handleEditSubmit,
      handleUploadBookFiles: state.handleUploadBookFiles,
      handleUploadFiles: state.handleUploadFiles,
      deleteBook: state.deleteBook,
      archiveBook: state.archiveBook,
      deleteBookFile: state.deleteBookFile,
    })),
  );
  const [actionBook, setActionBook] = useState<Book | null>(null);
  const [convertBook, setConvertBook] = useState<Book | null>(null);
  const [mergeBook, setMergeBook] = useState<Book | null>(null);
  const [doctorBook, setDoctorBook] = useState<Book | null>(null);
  const [viewMode, setViewMode] = useState<"grid" | "table">("table");
  const [selectedBookIds, setSelectedBookIds] = useState<string[]>([]);
  const [showBulkDeleteModal, setShowBulkDeleteModal] = useState(false);
  const [showBulkConvertModal, setShowBulkConvertModal] = useState(false);
  const [showBulkEditModal, setShowBulkEditModal] = useState(false);
  const [tagInput, setTagInput] = useState("");

  const handleAddTag = () => {
    const raw = tagInput.trim();
    if (!raw) return;
    const newTags = raw
      .split(",")
      .map((s) => s.trim().replace(/^,+|,+$/g, ""))
      .filter(Boolean);
    const existing = formData.subjects || [];
    const merged = Array.from(new Set([...existing, ...newTags]));
    setFormData({ subjects: merged });
    setTagInput("");
  };

  const {
    search,
    selectedLibraryId,
    editingBook,
    formData,
    submitting,
    bookFiles,
    uploadingBookFiles,
    coverTab,
    epubImages,
    loadingImages,
    linkUrl,
    coverPreview,
    pendingCover,
    searchSource,
    onlineSearchQuery,
    searching,
    searchResults,
    showUploadModal,
    uploadLibraryId,
    uploading,
    showLibraryModal,
    newLibraryName,
    bookToDelete,
    libraryToDelete,
    setSearch,
    setSelectedLibraryId,
    setSearchSource,
    setOnlineSearchQuery,
    setCoverTab,
    setLinkUrl,
    setFormData,
    setShowUploadModal,
    setUploadLibraryId,
    setShowLibraryModal,
    setNewLibraryName,
    setEditingBook,
    setSearchResults,
    setBookToDelete,
    setLibraryToDelete,
    openEditModal,
    handleSearchOnline,
    handleSelectResult,
    handleSelectEpubImage,
    handleImageUpload,
    handleLinkUpload,
    handleEditSubmit,
    handleUploadBookFiles,
    handleUploadFiles,
    deleteBookFile,
  } = store;

  const navigate = useNavigate();
  const user = useAuthStore((state) => state.user);
  const canImportCalibre = hasPermission(user, "calibre.sync");
  const [showCalibreModal, setShowCalibreModal] = useState(false);
  const [deleteFileId, setDeleteFileId] = useState<string | null>(null);
  const calibreImportMutation = useCalibreImportMutation();
  const { data: libraries = [] } = useLibrariesQuery();
  const createLibraryMutation = useCreateLibraryMutation();
  const updateLibraryMutation = useUpdateLibraryMutation();
  const deleteLibraryMutation = useDeleteLibraryMutation();

  const handleCreateLibrary = (e: React.SyntheticEvent) => {
    e.preventDefault();
    const name = newLibraryName.trim();
    if (!name) return;
    createLibraryMutation.mutate(name, {
      onSuccess: () => {
        setNewLibraryName("");
        toast.success(t("admin.library_created", "Library created"));
      },
    });
  };

  const debouncedSearch = useDebounce(search, 500);
  const {
    data: booksPages,
    isLoading,
    isFetching,
    fetchNextPage,
    hasNextPage,
    isFetchingNextPage,
    refetch,
  } = useBooksQuery(
    useMemo(
      () => ({
        limit: 24,
        search: debouncedSearch || undefined,
        library_id: selectedLibraryId || undefined,
      }),
      [debouncedSearch, selectedLibraryId],
    ),
  );

  const books = useMemo(
    () => booksPages?.pages.flatMap((page) => page.data || []) ?? [],
    [booksPages],
  );

  const selectedIndexMap = useMemo(
    () => new Map(selectedBookIds.map((id, i) => [id, i])),
    [selectedBookIds],
  );

  const bookMetaMap = useMemo(() => {
    const map = new Map<string, ReturnType<typeof parseMetadata>>();
    for (const book of books) {
      map.set(
        book.id,
        book.metadata_json ? parseMetadata(book.metadata_json) : {},
      );
    }
    return map;
  }, [books]);

  const selectedBooks = useMemo(() => {
    const bookMap = new Map(books.map((b) => [b.id, b]));
    return selectedBookIds
      .map((id) => bookMap.get(id))
      .filter((b): b is Book => Boolean(b));
  }, [books, selectedBookIds]);

  const allSelectedAudioFiles = useMemo(() => {
    return selectedBooks
      .flatMap((b) => b.files || [])
      .filter((f) => MERGEABLE_FORMATS.has(f.format.toLowerCase()));
  }, [selectedBooks]);

  const canBulkMerge = allSelectedAudioFiles.length >= 2;

  const canBulkConvert = selectedBooks.some((b) =>
    b.files?.some(isConvertibleBookFile),
  );

  useEffect(() => {
    setSelectedBookIds([]);
  }, [debouncedSearch, selectedLibraryId]);

  const isAllSelected =
    books.length > 0 && books.every((b) => selectedBookIds.includes(b.id));

  const toggleSelectAll = () => {
    if (isAllSelected) {
      setSelectedBookIds([]);
    } else {
      setSelectedBookIds(books.map((b) => b.id));
    }
  };

  const toggleSelectBook = (id: string, e?: React.MouseEvent) => {
    if (e) e.stopPropagation();
    setSelectedBookIds((prev) =>
      prev.includes(id) ? prev.filter((item) => item !== id) : [...prev, id],
    );
  };

  const getImageAssetUrl = (imagePath: string) => {
    if (!editingBook) return "";
    return `${API_BASE}/reader/${editingBook.id}/asset/${imagePath}`;
  };

  return (
    <div className="flex flex-col h-full bg-base-100">
      {/* Header Bar matching Roles/Users design */}
      <header className="px-4 py-4 sm:px-6 lg:px-8 lg:py-6 border-b border-base-200 flex items-center justify-between gap-3 sm:gap-4 bg-base-100/50 backdrop-blur-xl sticky top-0 z-10">
        <div className="min-w-0 flex-1">
          <h1 className="text-xl sm:text-2xl font-bold tracking-tight">
            {t("admin.books", "Books")}
          </h1>
          <p className="text-xs sm:text-sm text-base-content/60 mt-0.5 sm:mt-1 line-clamp-1 sm:line-clamp-none">
            {t(
              "admin.books_subtitle",
              "Manage EPUB novel files, libraries, and calibre imports.",
            )}
          </p>
        </div>
        <div className="flex items-center gap-2 shrink-0">
          <button
            type="button"
            onClick={async () => {
              await queryClient.invalidateQueries({ queryKey: ["books"] });
              await refetch();
              toast.info(t("common.refreshed", "Data refreshed"));
            }}
            className="btn btn-square btn-ghost btn-sm sm:btn-md"
            title={t("settings.refresh", "Refresh list")}
            aria-label={t("settings.refresh", "Refresh list")}
            disabled={isFetching}
          >
            <RefreshCw
              aria-hidden="true"
              className={`h-4 w-4 sm:h-5 sm:w-5 ${isFetching ? "animate-spin" : ""}`}
            />
          </button>
        </div>
      </header>

      {/* Main Content Area */}
      <div className="flex-1 overflow-auto p-4 sm:p-6 lg:p-8">
        <div className="max-w-7xl mx-auto w-full space-y-6">
          {/* Toolbar & Action Controls */}
          <div className="flex flex-col xl:flex-row items-stretch xl:items-center justify-between gap-3 sm:gap-4 mb-6">
            {/* Search, Library Filter & View Switcher */}
            <div className="flex flex-1 flex-col sm:flex-row items-stretch sm:items-center gap-2.5 sm:gap-3 min-w-0">
              <div className="relative flex-1 min-w-50 sm:min-w-60 max-w-md">
                <Search
                  className="absolute left-3.5 top-1/2 -translate-y-1/2 w-4 h-4 text-base-content/50 pointer-events-none z-10"
                  aria-hidden="true"
                />
                <input
                  type="text"
                  placeholder={t("admin.search_placeholder", "Search books...")}
                  aria-label={t("admin.search_placeholder", "Search books...")}
                  className="input input-bordered input-sm sm:input-md w-full pl-9.5 bg-base-100 rounded-xl"
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                />
              </div>

              <div className="flex items-center gap-2 shrink-0">
                <select
                  className="select select-bordered select-sm sm:select-md bg-base-100 rounded-xl min-w-35 sm:min-w-40 flex-1 sm:flex-initial"
                  value={selectedLibraryId}
                  aria-label={t("admin.all_libraries", "Filter by library")}
                  onChange={(e) => setSelectedLibraryId(e.target.value)}
                >
                  <option value="">
                    {t("admin.all_libraries", "All Libraries")}
                  </option>
                  {libraries.map((lib) => (
                    <option key={lib.id} value={lib.id}>
                      {lib.name}
                    </option>
                  ))}
                </select>

                <div className="join border border-base-200 rounded-xl p-0.5 bg-base-100 shrink-0">
                  <button
                    type="button"
                    onClick={() => setViewMode("grid")}
                    className={`join-item btn btn-xs sm:btn-sm ${viewMode === "grid" ? "btn-primary font-bold" : "btn-ghost text-base-content/70"}`}
                    title={t("admin.grid_view", "Grid view")}
                    aria-label={t("admin.grid_view", "Grid view")}
                    aria-pressed={viewMode === "grid"}
                  >
                    <LayoutGrid className="w-4 h-4" aria-hidden="true" />
                  </button>
                  <button
                    type="button"
                    onClick={() => setViewMode("table")}
                    className={`join-item btn btn-xs sm:btn-sm ${viewMode === "table" ? "btn-primary font-bold" : "btn-ghost text-base-content/70"}`}
                    title={t("admin.table_view", "Table view")}
                    aria-label={t("admin.table_view", "Table view")}
                    aria-pressed={viewMode === "table"}
                  >
                    <List className="w-4 h-4" aria-hidden="true" />
                  </button>
                </div>
              </div>
            </div>

            {/* Action Buttons */}
            <div className="flex items-center gap-1.5 sm:gap-2 w-full xl:w-auto shrink-0 justify-start xl:justify-end">
              <button
                onClick={() => setShowLibraryModal(true)}
                className="btn btn-outline btn-sm sm:btn-md gap-1.5 sm:gap-2 rounded-xl text-xs sm:text-sm flex-1 sm:flex-initial px-2 sm:px-4"
                title={t("admin.manage_libraries", "Manage Libraries")}
              >
                <Library className="w-3.5 h-3.5 sm:w-4 sm:h-4 shrink-0" />
                <span className="sm:hidden">
                  {t("admin.library", "Library")}
                </span>
                <span className="hidden sm:inline">
                  {t("admin.manage_libraries", "Manage Libraries")}
                </span>
              </button>
              {canImportCalibre && (
                <button
                  onClick={() => setShowCalibreModal(true)}
                  className="btn btn-outline btn-sm sm:btn-md gap-1.5 sm:gap-2 rounded-xl text-xs sm:text-sm flex-1 sm:flex-initial px-2 sm:px-4"
                  title={t("admin.calibre_import", "Import from Calibre")}
                >
                  <DatabaseBackup className="w-3.5 h-3.5 sm:w-4 sm:h-4 shrink-0" />
                  <span className="sm:hidden">
                    {t("admin.calibre_short", "Calibre")}
                  </span>
                  <span className="hidden sm:inline">
                    {t("admin.calibre_import", "Import from Calibre")}
                  </span>
                </button>
              )}
              <button
                onClick={() => setShowUploadModal(true)}
                className="btn btn-primary btn-sm sm:btn-md gap-1.5 sm:gap-2 rounded-xl font-medium text-xs sm:text-sm flex-1 sm:flex-initial px-2 sm:px-4"
                title={t("admin.upload", "Upload")}
              >
                <Upload className="w-3.5 h-3.5 sm:w-4 sm:h-4 shrink-0" />
                <span className="sm:hidden">
                  {t("admin.upload_short", "Upload")}
                </span>
                <span className="hidden sm:inline">
                  {t("admin.upload", "Upload")}
                </span>
              </button>
            </div>
          </div>

          {selectedBookIds.length > 0 && (
            <div className="mb-3 px-3 py-2 bg-primary/10 rounded-xl border border-primary/20 flex flex-col sm:flex-row sm:items-center justify-between gap-2 text-xs shadow-sm">
              <div className="flex items-center justify-between sm:justify-start gap-2 shrink-0">
                <span className="font-semibold text-primary whitespace-nowrap">
                  {t("admin.selected_books", "Selected {{count}} books", {
                    count: selectedBookIds.length,
                  })}
                </span>
                <button
                  type="button"
                  onClick={() => setSelectedBookIds([])}
                  className="btn btn-ghost btn-xs text-xs opacity-75 hover:opacity-100 h-6 min-h-0 whitespace-nowrap shrink-0 gap-1 px-1.5"
                >
                  <X className="w-3 h-3" />
                  <span>{t("common.deselect_all", "Clear selection")}</span>
                </button>
              </div>
              <div className="grid grid-cols-2 sm:flex sm:flex-wrap sm:items-center gap-1.5 w-full sm:w-auto pt-2 sm:pt-0 border-t border-primary/15 sm:border-t-0 shrink-0">
                {canBulkMerge && (
                  <button
                    type="button"
                    title={t("audiobook.merge", "Merge into audiobook")}
                    onClick={() => {
                      const targetBook = selectedBooks[0];
                      if (targetBook) {
                        setMergeBook({
                          ...targetBook,
                          files: allSelectedAudioFiles,
                        });
                      }
                    }}
                    className="btn btn-outline btn-xs h-8 min-h-8 px-2.5 gap-1.5 rounded-lg text-xs font-medium justify-center items-center whitespace-nowrap"
                  >
                    <AudioLines className="w-3.5 h-3.5 shrink-0" />
                    <span className="truncate whitespace-nowrap">{t("audiobook.merge_short", "Gộp audiobook")}</span>
                  </button>
                )}
                <button
                  type="button"
                  title={t("admin.bulk_download", "Bulk Download")}
                  onClick={() => {
                    const booksWithFiles = selectedBooks.filter(
                      (b) => b.files && b.files.length > 0,
                    );
                    if (booksWithFiles.length === 0) return;
                    const { addBulkDownloads, open } =
                      useDownloadManagerStore.getState();
                    addBulkDownloads(
                      booksWithFiles.map((book) => ({
                        bookId: book.id,
                        title: book.title,
                        coverUrl: book.cover_url,
                        format: book.files?.[0]?.format || "EPUB",
                        sizeBytes: book.files?.[0]?.size_bytes,
                      })),
                      false,
                    );
                    open();
                    toast.success(
                      t(
                        "admin.bulk_download_started",
                        "Added {{count}} books to download queue",
                        { count: booksWithFiles.length },
                      ),
                    );
                  }}
                  className="btn btn-outline btn-xs h-8 min-h-8 px-2.5 gap-1.5 rounded-lg text-xs font-medium justify-center items-center whitespace-nowrap"
                  disabled={
                    !selectedBooks.some((b) => b.files && b.files.length > 0)
                  }
                >
                  <Download className="w-3.5 h-3.5 shrink-0" />
                  <span className="truncate whitespace-nowrap">{t("admin.bulk_download_short", "Tải về")}</span>
                </button>
                <button
                  type="button"
                  title={t("library.bulk_edit_metadata_title", "Edit Metadata")}
                  onClick={() => setShowBulkEditModal(true)}
                  className="btn btn-outline btn-xs h-8 min-h-8 px-2.5 gap-1.5 rounded-lg text-xs font-medium justify-center items-center whitespace-nowrap"
                >
                  <Layers className="w-3.5 h-3.5 shrink-0" />
                  <span className="truncate whitespace-nowrap">{t("admin.bulk_edit_short", "Sửa metadata")}</span>
                </button>
                {canBulkConvert && (
                  <button
                    type="button"
                    title={t("book.convert_format", "Convert format")}
                    onClick={() => setShowBulkConvertModal(true)}
                    className="btn btn-outline btn-xs h-8 min-h-8 px-2.5 gap-1.5 rounded-lg text-xs font-medium justify-center items-center whitespace-nowrap"
                  >
                    <FileText className="w-3.5 h-3.5 shrink-0" />
                    <span className="truncate whitespace-nowrap">{t("book.convert_format_short", "Đổi định dạng")}</span>
                  </button>
                )}
                <button
                  type="button"
                  title={t("admin.delete_selected_books", "Delete selected")}
                  onClick={() => setShowBulkDeleteModal(true)}
                  className={`btn btn-error btn-xs h-8 min-h-8 px-2.5 gap-1.5 rounded-lg text-xs font-medium justify-center items-center whitespace-nowrap text-error-content ${
                    ((canBulkMerge ? 1 : 0) + (canBulkConvert ? 1 : 0)) % 2 === 0
                      ? "col-span-2 sm:col-span-1"
                      : ""
                  }`}
                >
                  <Trash2 className="w-3.5 h-3.5 shrink-0" />
                  <span className="truncate whitespace-nowrap">{t("common.delete", "Xóa")}</span>
                </button>
              </div>
            </div>
          )}

          {isLoading ? (
            <div className="flex items-center justify-center py-20 opacity-50">
              <Loader2 className="h-8 w-8 animate-spin text-primary mr-3" />
              {t("common.loading")}
            </div>
          ) : books.length === 0 ? (
            <div className="rounded-2xl border border-dashed border-base-300 bg-base-100 p-12 sm:p-16 text-center flex flex-col items-center justify-center gap-3 shadow-xs">
              <div className="grid h-14 w-14 place-items-center rounded-2xl bg-primary/10 text-primary mb-1">
                <BookOpen className="h-7 w-7" />
              </div>
              <div>
                <h3 className="text-base sm:text-lg font-bold text-base-content">
                  {t("common.no_data", "No Data Found")}
                </h3>
                <p className="text-xs sm:text-sm text-base-content/60 mt-1 max-w-sm">
                  {t(
                    "admin.no_books_hint",
                    "Configure a library in the system and upload EPUB files.",
                  )}
                </p>
              </div>
            </div>
          ) : (
            <>
              {viewMode === "grid" ? (
                <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-4 xl:grid-cols-5 2xl:grid-cols-6 gap-4 mb-8">
                  {books.map((book) => {
                    const selIndex = selectedIndexMap.get(book.id);
                    const isSelected = selIndex !== undefined;
                    return (
                      <BookCard
                        key={book.id}
                        book={book}
                        onClick={() => setActionBook(book)}
                        selected={isSelected}
                        selectionIndex={isSelected ? selIndex + 1 : undefined}
                        onSelectToggle={() => toggleSelectBook(book.id)}
                      />
                    );
                  })}
                </div>
              ) : (
                <div className="overflow-x-auto border border-base-200 rounded-2xl bg-base-100 shadow-xs mb-8">
                  <table className="table table-zebra w-full">
                    <thead>
                      <tr className="bg-base-200/50 text-base-content/70">
                        <th className="w-12 text-center">
                          <input
                            type="checkbox"
                            className="checkbox checkbox-sm checkbox-primary"
                            checked={isAllSelected}
                            aria-label={t("common.select_all", "Select all books")}
                            onChange={toggleSelectAll}
                          />
                        </th>
                        <th className="w-[34%] max-w-85">
                          {t("admin.books", "Books")}
                        </th>
                        <th className="w-[16%] max-w-45">
                          {t("admin.author", "Author")}
                        </th>
                        <th className="w-[26%] max-w-70">
                          {t("admin.series", "Series")}
                        </th>
                        <th className="text-right">
                          {t("admin.actions", "Actions")}
                        </th>
                      </tr>
                    </thead>
                    <tbody>
                      {books.map((book) => {
                        const selIndex = selectedIndexMap.get(book.id);
                        const isSelected = selIndex !== undefined;
                        const meta = bookMetaMap.get(book.id) || {};
                        const seriesName = meta.series
                          ? meta.series_index
                            ? `${meta.series} #${meta.series_index}`
                            : meta.series
                          : "-";
                        const authorName =
                          book.author_name ||
                          book.author_id ||
                          t("library.unknown_author", "Unknown");
                        const file_id = book.files?.[0]?.id;
                        const hasEpub = Boolean(
                          book.files?.some(
                            (f) =>
                              f.format?.toLowerCase() === "epub" ||
                              f.path?.toLowerCase().endsWith(".epub"),
                          ),
                        );

                        return (
                          <tr
                            key={book.id}
                            className={`hover ${isSelected ? "bg-primary/5" : ""}`}
                          >
                            <td
                              className="text-center"
                              onClick={(e) => e.stopPropagation()}
                            >
                              <button
                                type="button"
                                role="checkbox"
                                aria-checked={isSelected}
                                aria-label={
                                  isSelected
                                    ? `${t("common.selected", "Selected")} #${selIndex + 1}: ${book.title}`
                                    : `${t("common.select", "Select")}: ${book.title}`
                                }
                                onClick={() => toggleSelectBook(book.id)}
                                className="inline-flex items-center justify-center cursor-pointer select-none"
                                title={
                                  isSelected
                                    ? `Selection #${selIndex + 1}`
                                    : undefined
                                }
                              >
                                <div
                                  className={`h-5.5 min-w-5.5 rounded-md flex items-center justify-center border transition-all select-none ${
                                    isSelected
                                      ? `bg-primary border-primary text-primary-content scale-105 shadow-xs ${
                                          selIndex + 1 >= 100
                                            ? "px-1.5"
                                            : "px-1"
                                        }`
                                      : "border-base-content/30 bg-base-100 hover:border-primary w-5.5"
                                  }`}
                                >
                                  {isSelected ? (
                                    <span
                                      className={`font-black leading-none tabular-nums text-center flex items-center justify-center tracking-tight ${
                                        selIndex + 1 >= 100
                                          ? "text-[10px]"
                                          : selIndex + 1 >= 10
                                            ? "text-[11px]"
                                            : "text-xs"
                                      }`}
                                    >
                                      {selIndex + 1}
                                    </span>
                                  ) : null}
                                </div>
                              </button>
                            </td>
                            <td>
                              <button
                                type="button"
                                className="flex w-full items-center gap-3 text-left cursor-pointer"
                                onClick={() => setActionBook(book)}
                              >
                                <div className="w-10 h-14 bg-base-300 rounded shadow-xs overflow-hidden shrink-0 relative flex items-center justify-center">
                                  {book.cover_url ? (
                                    <img
                                      src={getMediaUrl(
                                        book.cover_url,
                                        book.id,
                                        book.updated_at,
                                      )}
                                      alt=""
                                      width={40}
                                      height={56}
                                      loading="lazy"
                                      decoding="async"
                                      className="w-full h-full object-cover"
                                    />
                                  ) : (
                                    <span className="text-[9px] font-bold opacity-50 text-center px-1 uppercase">
                                      {t("book.novel_label")}
                                    </span>
                                  )}
                                </div>
                                <div className="min-w-0 flex-1">
                                  <div
                                    className="font-bold text-sm text-base-content line-clamp-2 wrap-break-word hover:text-primary transition-colors"
                                    title={book.title}
                                  >
                                    {book.title}
                                  </div>
                                  {book.files && book.files.length > 0 && (
                                    <div className="text-xs opacity-60 flex items-center gap-1.5 mt-0.5">
                                      <span className="badge badge-ghost badge-xs uppercase font-mono">
                                        {book.files[0].format}
                                      </span>
                                      <span>
                                        {formatFileSize(
                                          book.files[0].size_bytes,
                                        )}
                                      </span>
                                    </div>
                                  )}
                                </div>
                              </button>
                            </td>
                            <td className="text-sm opacity-80">
                              <span
                                className="line-clamp-2 wrap-break-word"
                                title={authorName}
                              >
                                {authorName}
                              </span>
                            </td>
                            <td className="text-sm opacity-80">
                              <span
                                className={
                                  seriesName === "-"
                                    ? "opacity-50"
                                    : "line-clamp-2 wrap-break-word"
                                }
                                title={seriesName}
                              >
                                {seriesName}
                              </span>
                            </td>
                            <td className="text-right">
                              <div
                                className="flex items-center justify-end gap-1"
                                onClick={(e) => e.stopPropagation()}
                              >
                                <button
                                  type="button"
                                  onClick={() => {
                                    navigate(
                                      `/reader/${book.id}${file_id ? `?file_id=${encodeURIComponent(file_id)}` : ""}`,
                                    );
                                  }}
                                  className="btn btn-ghost btn-xs btn-square"
                                  title={t("reader.read", "Read")}
                                  aria-label={`${t("reader.read", "Read")}: ${book.title}`}
                                >
                                  <Eye className="w-4 h-4 text-primary" aria-hidden="true" />
                                </button>
                                {hasEpub && (
                                  <button
                                    type="button"
                                    onClick={() => setDoctorBook(book)}
                                    className="btn btn-ghost btn-xs btn-square text-primary"
                                    title={t("doctor.button", "Book Doctor")}
                                    aria-label={`${t("doctor.button", "Book Doctor")}: ${book.title}`}
                                  >
                                    <Stethoscope className="w-4 h-4" aria-hidden="true" />
                                  </button>
                                )}
                                <button
                                  type="button"
                                  onClick={() => openEditModal(book)}
                                  className="btn btn-ghost btn-xs btn-square"
                                  title={t("admin.edit", "Edit")}
                                  aria-label={`${t("admin.edit", "Edit")}: ${book.title}`}
                                >
                                  <Edit3 className="w-4 h-4 text-base-content/70" aria-hidden="true" />
                                </button>
                                <button
                                  type="button"
                                  onClick={() => setBookToDelete(book)}
                                  className="btn btn-ghost btn-xs btn-square text-error"
                                  title={t("admin.delete", "Delete")}
                                  aria-label={`${t("admin.delete", "Delete")}: ${book.title}`}
                                >
                                  <Trash2 className="w-4 h-4" aria-hidden="true" />
                                </button>
                              </div>
                            </td>
                          </tr>
                        );
                      })}
                    </tbody>
                  </table>
                </div>
              )}

              {hasNextPage && (
                <div className="flex justify-center mt-auto pt-8">
                  <button
                    className="btn btn-primary btn-outline"
                    onClick={() => void fetchNextPage()}
                    disabled={isFetchingNextPage}
                  >
                    {isFetchingNextPage ? (
                      <span className="loading loading-spinner loading-sm"></span>
                    ) : (
                      t("common.load_more")
                    )}
                  </button>
                </div>
              )}
            </>
          )}
        </div>
      </div>

      {actionBook && (
        <Suspense fallback={null}>
          <BookActionModal
            book={actionBook}
            onClose={() => setActionBook(null)}
            onRead={(book) => {
              const file_id = book.files?.[0]?.id;
              setActionBook(null);
              navigate(
                `/reader/${book.id}${file_id ? `?file_id=${encodeURIComponent(file_id)}` : ""}`,
              );
            }}
            onDoctor={(book) => {
              setActionBook(null);
              setDoctorBook(book);
            }}
            onEdit={(book) => {
              setActionBook(null);
              openEditModal(book);
            }}
            onDelete={(book) => {
              setActionBook(null);
              setBookToDelete(book);
            }}
            onArchive={(book) => {
              setActionBook(null);
              void store.archiveBook(book.id, book.status !== "archived");
            }}
            onConvert={(book) => {
              setActionBook(null);
              setConvertBook(book);
            }}
            onMerge={(book) => {
              setActionBook(null);
              setMergeBook(book);
            }}
            onDownload={(book) => {
              if (!book.files?.length) return;
              const { addDownload, open } = useDownloadManagerStore.getState();
              addDownload({
                bookId: book.id,
                fileId: book.files[0]?.id,
                title: book.title,
                coverUrl: book.cover_url,
                format: book.files[0]?.format || "EPUB",
                sizeBytes: book.files[0]?.size_bytes,
              });
              open();
            }}
          />
        </Suspense>
      )}

      {editingBook && (
        <dialog className="modal modal-open">
          <div className="modal-box w-11/12 max-w-[96vw] 2xl:max-w-[1700px] h-[95vh] max-h-[96vh] bg-base-100 shadow-2xl p-0 overflow-hidden flex flex-col rounded-2xl">
            <header className="px-6 py-4 border-b border-base-200 bg-base-200/30 flex items-center justify-between shrink-0">
              <div>
                <h3 className="text-xl font-black">
                  {t("admin.metadata", "Metadata")}
                </h3>
                <p className="text-xs opacity-50 mt-0.5 font-mono truncate max-w-sm">
                  {editingBook?.id}
                </p>
              </div>
              <button
                onClick={() => setEditingBook(null)}
                className="btn btn-sm btn-circle btn-ghost text-base-content/70 hover:text-base-content"
                aria-label={t("common.close", "Close")}
              >
                <X className="w-4 h-4 sm:w-5 sm:h-5 stroke-[2.5]" />
              </button>
            </header>

            <div className="flex-1 overflow-y-auto">
              <div className="grid grid-cols-1 lg:grid-cols-[340px_1fr] gap-0 min-h-0">
                <div className="flex flex-col gap-4 p-6 border-r border-base-200 bg-base-200/10">
                  <span className="text-xs font-bold text-primary uppercase tracking-wider">
                    {t("admin.cover_image", "Cover Image")}
                  </span>

                  <div className="flex flex-col items-center gap-2 p-3.5 bg-base-200/30 border border-base-200 rounded-xl">
                    <div className="w-44 aspect-[3/4.12] rounded-xl bg-base-300 border border-base-300 overflow-hidden shadow-md flex items-center justify-center">
                      {coverPreview ? (
                        <img
                          src={
                            coverPreview.startsWith("blob:") ||
                            coverPreview.startsWith("http")
                              ? coverPreview
                              : getMediaUrl(
                                  coverPreview,
                                  editingBook?.id,
                                  editingBook?.updated_at,
                                )
                          }
                          alt={t("common.alt_cover")}
                          loading="lazy"
                          className="w-full h-full object-cover"
                        />
                      ) : (
                        <div className="flex flex-col items-center justify-center text-base-content/30 gap-1.5">
                          <ImageIcon size={28} />
                          <span className="text-[10px] font-bold uppercase">
                            {t("admin.no_cover", "No Cover")}
                          </span>
                        </div>
                      )}
                    </div>
                  </div>

                  <div className="flex gap-1 flex-nowrap">
                    <button
                      type="button"
                      onClick={() => setCoverTab("book")}
                      className={`btn btn-xs flex-1 gap-1 whitespace-nowrap rounded-lg ${coverTab === "book" ? "btn-primary" : "btn-ghost"}`}
                    >
                      <BookOpen size={12} /> {t("admin.in_book", "In Book")}
                    </button>
                    <button
                      type="button"
                      onClick={() => setCoverTab("upload")}
                      className={`btn btn-xs flex-1 gap-1 whitespace-nowrap rounded-lg ${coverTab === "upload" ? "btn-primary" : "btn-ghost"}`}
                    >
                      <Upload size={12} /> {t("admin.upload", "Upload")}
                    </button>
                    <button
                      type="button"
                      onClick={() => setCoverTab("link")}
                      className={`btn btn-xs flex-1 gap-1 whitespace-nowrap rounded-lg ${coverTab === "link" ? "btn-primary" : "btn-ghost"}`}
                    >
                      <LinkIcon size={12} /> {t("admin.url", "URL")}
                    </button>
                  </div>

                  {/* Tab Content */}
                  <div className="flex-1 min-h-0">
                    {coverTab === "book" && (
                      <div className="flex flex-col gap-1.5 max-h-56 sm:max-h-64 lg:max-h-72 overflow-y-auto overscroll-contain pr-1 rounded-xl">
                        {loadingImages ? (
                          <div className="flex items-center justify-center py-6 opacity-50">
                            <Loader2 className="w-4 h-4 animate-spin mr-2" />{" "}
                            {t("common.loading", "Loading...")}
                          </div>
                        ) : epubImages.length > 0 ? (
                          epubImages.map((img) => {
                            const fileName = img.split("/").pop() || img;
                            const isSelected =
                              pendingCover?.type === "epub" &&
                              pendingCover.value === img;
                            return (
                              <button
                                type="button"
                                key={img}
                                onClick={() => handleSelectEpubImage(img)}
                                className={`flex items-center gap-2.5 p-2 rounded-lg cursor-pointer transition-colors text-left border ${
                                  isSelected
                                    ? "bg-primary/15 border-primary/40 text-primary font-semibold"
                                    : "hover:bg-primary/10 border-transparent hover:border-primary/20"
                                }`}
                              >
                                <img
                                  src={getImageAssetUrl(img)}
                                  alt={fileName}
                                  loading="lazy"
                                  className="w-9 h-12 object-cover rounded-lg bg-base-200 border border-base-200 shrink-0"
                                />
                                <span className="text-xs truncate min-w-0 flex-1">
                                  {fileName}
                                </span>
                                {isSelected && (
                                  <span className="badge badge-primary badge-xs shrink-0">
                                    ✓
                                  </span>
                                )}
                              </button>
                            );
                          })
                        ) : (
                          <div className="text-xs opacity-50 text-center py-4">
                            {t(
                              "admin.no_images_in_epub",
                              "No images found in EPUB",
                            )}
                          </div>
                        )}
                      </div>
                    )}

                    {coverTab === "upload" && (
                      <label className="flex flex-col items-center justify-center gap-2 p-4 border-2 border-dashed border-base-300 rounded-xl cursor-pointer hover:border-primary/30 hover:bg-primary/5 transition-colors min-h-25">
                        <input
                          type="file"
                          accept="image/png,image/jpeg,image/jpg,image/gif,image/webp"
                          onChange={handleImageUpload}
                          className="hidden"
                        />
                        <Upload size={22} className="opacity-50" />
                        <span className="text-xs font-medium opacity-70">
                          {t(
                            "admin.click_choose_image",
                            "Click to choose image",
                          )}
                        </span>
                        <span className="text-[10px] opacity-40">
                          PNG, JPEG, GIF, WebP
                        </span>
                      </label>
                    )}

                    {coverTab === "link" && (
                      <form
                        onSubmit={(e) => {
                          e.preventDefault();
                          handleLinkUpload();
                        }}
                        className="flex flex-col gap-2"
                      >
                        <span className="text-[11px] font-bold opacity-60">
                          {t("admin.paste_image_url", "Paste image URL")}
                        </span>
                        <input
                          type="url"
                          placeholder="https://example.com/cover.jpg"
                          value={linkUrl}
                          onChange={(e) => setLinkUrl(e.target.value)}
                          className="input input-bordered input-sm w-full text-xs rounded-lg"
                        />
                        <button
                          type="submit"
                          disabled={!linkUrl.trim()}
                          className="btn btn-sm btn-primary w-full rounded-lg"
                        >
                          {t("admin.apply", "Apply")}
                        </button>
                      </form>
                    )}
                  </div>

                  <div className="border-t border-base-200 pt-4">
                    <div className="mb-2 flex items-center justify-between gap-2">
                      <span className="text-xs font-bold text-primary uppercase tracking-wider">
                        {t("admin.book_files", "Book Files")}
                      </span>
                      <span className="text-[10px] font-bold text-base-content/40">
                        {bookFiles.length}
                      </span>
                    </div>
                    <label
                      className={`mb-3 flex min-h-20 cursor-pointer flex-col items-center justify-center gap-1.5 rounded-xl border-2 border-dashed border-base-300 p-3 text-center transition-colors hover:border-primary/30 hover:bg-primary/5 ${uploadingBookFiles ? "pointer-events-none opacity-60" : ""}`}
                    >
                      <input
                        type="file"
                        multiple
                        accept={BOOK_FILE_ACCEPT}
                        onChange={handleUploadBookFiles}
                        className="hidden"
                        disabled={uploadingBookFiles}
                      />
                      {uploadingBookFiles ? (
                        <Loader2
                          size={18}
                          className="animate-spin text-primary"
                        />
                      ) : (
                        <FilePlus2 size={18} className="text-primary" />
                      )}
                      <span className="text-xs font-medium opacity-70">
                        {uploadingBookFiles
                          ? t("admin.uploading", "Uploading...")
                          : t("admin.add_formats", "Add formats")}
                      </span>
                      <span className="text-[10px] opacity-40">
                        EPUB, MOBI, AZW, PDF, DOCX, TXT
                      </span>
                    </label>
                    <div className="flex flex-col gap-1.5">
                      {bookFiles.length > 0 ? (
                        bookFiles.map((file: BookFile) => (
                          <div
                            key={file.id}
                            className="flex min-w-0 items-center gap-2 rounded-lg border border-base-200 bg-base-100/70 p-2"
                          >
                            <FileText className="h-4 w-4 shrink-0 text-base-content/45" />
                            <div className="min-w-0 flex-1">
                              <div className="truncate text-xs font-semibold">
                                {fileNameFromPath(file.path)}
                              </div>
                              <div className="text-[10px] uppercase text-base-content/45">
                                {file.format || "file"} ·{" "}
                                {formatFileSize(file.size_bytes)}
                              </div>
                            </div>
                            {bookFiles.length > 1 && (
                              <button
                                type="button"
                                onClick={() => {
                                  setDeleteFileId(file.id);
                                }}
                                className="btn btn-ghost btn-square btn-xs text-error hover:bg-error/15 rounded-lg"
                                title={t(
                                  "admin.delete_file",
                                  "Delete file format",
                                )}
                              >
                                <Trash2 className="h-3.5 w-3.5" />
                              </button>
                            )}
                          </div>
                        ))
                      ) : (
                        <div className="rounded-lg bg-base-200/40 px-3 py-2 text-center text-xs text-base-content/45">
                          {t("admin.no_files_attached")}
                        </div>
                      )}
                    </div>
                  </div>
                </div>

                {/* ========== RIGHT COLUMN: Metadata Form ========== */}
                <div className="flex flex-col gap-5 p-4 sm:p-6 overflow-y-auto">
                  {/* Online Search Widget - Flat & Spacious */}
                  <div className="space-y-3 pb-5 border-b border-base-200">
                    <div className="flex items-center justify-between gap-2">
                      <div className="flex items-center gap-2">
                        <div className="p-1.5 rounded-lg bg-primary/10 text-primary shrink-0">
                          <Globe size={16} />
                        </div>
                        <span className="font-bold text-sm text-base-content">
                          {t("admin.search_online_title")}
                        </span>
                      </div>
                      <div className="flex items-center gap-1.5 shrink-0">
                        <span className="text-xs text-base-content/50 hidden sm:inline">
                          {t("admin.source", "Source")}:
                        </span>
                        <select
                          className="select select-bordered select-xs sm:select-sm bg-base-100 rounded-lg text-xs font-medium h-7 sm:h-8"
                          value={searchSource}
                          onChange={(e) => setSearchSource(e.target.value)}
                          aria-label={t("admin.source", "Source")}
                        >
                          <option value="fallback">
                            {t("admin.source_auto")}
                          </option>
                          <option value="anilist">
                            {t("admin.source_anilist")}
                          </option>
                          <option value="google">
                            {t("admin.source_google")}
                          </option>
                          <option value="openlibrary">
                            {t("admin.source_openlibrary")}
                          </option>
                        </select>
                      </div>
                    </div>

                    <div className="relative flex items-center w-full">
                      <Search className="absolute left-3.5 w-4 h-4 text-base-content/40 pointer-events-none" />
                      <input
                        type="text"
                        className="input input-bordered w-full h-11 sm:h-12 pl-10 pr-24 sm:pr-28 text-sm rounded-xl bg-base-100 font-medium focus:border-primary transition-all"
                        placeholder={t("admin.online_search_placeholder")}
                        value={onlineSearchQuery}
                        onChange={(e) => setOnlineSearchQuery(e.target.value)}
                        onKeyDown={(e) => {
                          if (e.key === "Enter") {
                            e.preventDefault();
                            handleSearchOnline();
                          }
                        }}
                      />
                      <button
                        type="button"
                        onClick={handleSearchOnline}
                        disabled={searching}
                        className="btn btn-sm sm:btn-md btn-primary absolute right-1.5 h-8 sm:h-9 min-h-8 sm:min-h-9 px-3 sm:px-4 rounded-lg font-bold gap-1.5 text-xs sm:text-sm shadow-xs"
                      >
                        {searching ? (
                          <Loader2 className="w-3.5 h-3.5 animate-spin" />
                        ) : (
                          <Search className="w-3.5 h-3.5 hidden sm:inline" />
                        )}
                        {searching ? t("admin.searching") : t("common.search")}
                      </button>
                    </div>

                    {searchResults.length > 0 && (
                      <div className="border border-base-200 rounded-xl bg-base-100 overflow-hidden divide-y divide-base-200 max-h-64 overflow-y-auto shadow-sm">
                        <div className="flex justify-between items-center px-3 py-2 bg-base-200/40 text-xs font-semibold text-base-content/70">
                          <span>{t("admin.select_result_hint")}</span>
                          <button
                            type="button"
                            onClick={() => setSearchResults([])}
                            className="text-xs text-error font-semibold hover:underline cursor-pointer"
                          >
                            {t("common.close")}
                          </button>
                        </div>
                        {searchResults.map((res, idx) => (
                          <div
                            key={idx}
                            onClick={() => handleSelectResult(res)}
                            className="flex items-center gap-3 p-3 hover:bg-base-200/60 cursor-pointer transition-colors"
                          >
                            {res.cover_image ? (
                              <img
                                src={getMediaUrl(
                                  res.cover_image,
                                  editingBook?.id,
                                )}
                                loading="lazy"
                                alt={res.title}
                                className="w-10 h-14 object-cover rounded-lg bg-base-200 border border-base-200 shrink-0 shadow-2xs"
                              />
                            ) : (
                              <div className="w-10 h-14 rounded-lg bg-base-200 border border-base-200 flex items-center justify-center text-[9px] text-base-content/40 font-bold shrink-0">
                                —
                              </div>
                            )}
                            <div className="flex flex-col justify-center min-w-0 flex-1">
                              <strong className="text-sm font-semibold text-base-content hover:text-primary truncate leading-snug">
                                {res.title}
                              </strong>
                              <span className="text-xs text-base-content/60 truncate mt-0.5">
                                {res.creator || "Unknown author"}
                              </span>
                              {res.publisher && (
                                <span className="text-[11px] text-base-content/40 truncate">
                                  {res.publisher}
                                </span>
                              )}
                            </div>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>

                  {/* Form Fields */}
                  <form
                    onSubmit={handleEditSubmit}
                    id="metadata-form"
                    className="flex flex-col gap-5"
                  >
                    <div className="flex flex-col gap-1.5 w-full">
                      <label className="text-xs font-bold text-base-content/80 pl-1">
                        {t("book.title", "Title")}
                      </label>
                      <input
                        type="text"
                        required
                        className="input input-bordered input-md text-sm rounded-xl w-full font-medium"
                        value={formData.title}
                        onChange={(e) => setFormData({ title: e.target.value })}
                      />
                    </div>

                    <div className="flex flex-col gap-1.5 w-full">
                      <label className="text-xs font-bold text-base-content/80 pl-1">
                        {t("book.author", "Author")}
                      </label>
                      <input
                        type="text"
                        className="input input-bordered input-md text-sm rounded-xl w-full font-medium"
                        value={formData.author}
                        onChange={(e) =>
                          setFormData({ author: e.target.value })
                        }
                      />
                    </div>

                    <div className="flex flex-col sm:flex-row gap-4">
                      <div className="flex flex-col gap-1.5 flex-1 min-w-0">
                        <label className="text-xs font-bold text-base-content/80 pl-1">
                          {t("book.series", "Series")}
                        </label>
                        <input
                          type="text"
                          className="input input-bordered input-md text-sm rounded-xl w-full font-medium"
                          value={formData.series}
                          onChange={(e) =>
                            setFormData({ series: e.target.value })
                          }
                        />
                      </div>
                      <div className="flex flex-col gap-1.5 sm:w-28 shrink-0">
                        <label className="text-xs font-bold text-base-content/80 pl-1">
                          {t("book.series_index", "Series Index")}
                        </label>
                        <input
                          type="text"
                          className="input input-bordered input-md text-sm rounded-xl w-full font-mono text-center font-medium"
                          value={formData.series_index}
                          onChange={(e) =>
                            setFormData({ series_index: e.target.value })
                          }
                        />
                      </div>
                    </div>

                    <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                      <div className="flex flex-col gap-1.5 w-full">
                        <label className="text-xs font-bold text-base-content/80 pl-1">
                          {t("book.publisher", "Publisher")}
                        </label>
                        <input
                          type="text"
                          className="input input-bordered input-md text-sm rounded-xl w-full font-medium"
                          value={formData.publisher}
                          onChange={(e) =>
                            setFormData({ publisher: e.target.value })
                          }
                        />
                      </div>
                      <div className="flex flex-col gap-1.5 w-full">
                        <label className="text-xs font-bold text-base-content/80 pl-1">
                          {t("book.date", "Date")}
                        </label>
                        <input
                          type="text"
                          className="input input-bordered input-md text-sm rounded-xl w-full font-medium"
                          value={formData.date}
                          onChange={(e) =>
                            setFormData({ date: e.target.value })
                          }
                        />
                      </div>
                    </div>

                    <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                      <div className="flex flex-col gap-1.5 w-full">
                        <label className="text-xs font-bold text-base-content/80 pl-1">
                          {t("book.language", "Language")}
                        </label>
                        <input
                          type="text"
                          className="input input-bordered input-md text-sm rounded-xl w-full font-mono font-medium"
                          value={formData.language}
                          onChange={(e) =>
                            setFormData({ language: e.target.value })
                          }
                        />
                      </div>
                      <div className="flex flex-col gap-1.5 w-full">
                        <label className="text-xs font-bold text-base-content/80 pl-1">
                          {t("book.age_rating", "Age Rating")}
                        </label>
                        <select
                          value={formData.age_rating || ""}
                          onChange={(e) =>
                            setFormData({ age_rating: e.target.value })
                          }
                          className="select select-bordered select-md text-sm rounded-xl w-full font-medium"
                        >
                          <option value="">{t("common.none", "None")}</option>
                          <option value="safe">{t("book.age_safe")}</option>
                          <option value="teen">{t("book.age_teen")}</option>
                          <option value="mature">{t("book.age_mature")}</option>
                          <option value="explicit">
                            {t("book.age_explicit")}
                          </option>
                        </select>
                      </div>
                    </div>

                    {/* Tags Chip Editor */}
                    <div className="flex flex-col gap-2 w-full">
                      <label className="text-xs font-bold text-base-content/80 pl-1">
                        {t("book.tags", "Tags / Subjects")}
                      </label>
                      <div className="flex flex-col gap-2.5">
                        <div className="flex gap-2 w-full">
                          <input
                            type="text"
                            value={tagInput}
                            onChange={(e) => setTagInput(e.target.value)}
                            onKeyDown={(e) => {
                              if (e.key === "Enter" || e.key === ",") {
                                e.preventDefault();
                                handleAddTag();
                              }
                            }}
                            placeholder={t(
                              "book.add_tag_placeholder",
                              "Add tag and press Enter...",
                            )}
                            className="input input-md input-bordered flex-1 bg-base-100 text-sm rounded-xl font-medium"
                          />
                          <button
                            type="button"
                            onClick={handleAddTag}
                            disabled={!tagInput.trim()}
                            className="btn btn-md btn-primary rounded-xl gap-1.5 font-bold shrink-0 px-4"
                          >
                            <Plus className="w-4 h-4" />
                            {t("common.add", "Add")}
                          </button>
                        </div>

                        {formData.subjects.length > 0 && (
                          <div className="flex flex-wrap gap-1.5 items-center">
                            {formData.subjects.map((sub, sIdx) => (
                              <span
                                key={sIdx}
                                className="badge badge-md badge-primary/10 text-primary border border-primary/20 gap-1.5 py-3 px-3 text-xs font-semibold rounded-lg"
                              >
                                {sub}
                                <button
                                  type="button"
                                  onClick={() => {
                                    const next = formData.subjects.filter(
                                      (_, i) => i !== sIdx,
                                    );
                                    setFormData({ subjects: next });
                                  }}
                                  className="hover:text-error ml-0.5 cursor-pointer font-bold text-xs"
                                >
                                  ✕
                                </button>
                              </span>
                            ))}
                          </div>
                        )}
                      </div>
                    </div>

                    <div className="flex flex-col gap-1.5 w-full">
                      <label className="text-xs font-bold text-base-content/80 pl-1">
                        {t("book.description", "Description")}
                      </label>
                      <textarea
                        rows={5}
                        className="textarea textarea-bordered textarea-md w-full leading-relaxed resize-y text-sm rounded-xl"
                        value={formData.description}
                        onChange={(e) =>
                          setFormData({ description: e.target.value })
                        }
                      />
                    </div>

                    {editingBook?.metadata_json && (
                      <div className="flex flex-col gap-1.5 w-full mt-2">
                        <label className="text-xs font-bold text-base-content/80 pl-1">
                          {t("book.identifiers", "Identifiers")}
                        </label>
                        <div className="bg-base-200/50 p-3.5 rounded-xl text-xs font-mono break-all max-h-36 overflow-y-auto">
                          {(() => {
                            try {
                              const meta = JSON.parse(
                                editingBook.metadata_json,
                              );
                              return meta.identifier
                                ? JSON.stringify(meta.identifier, null, 2)
                                : "No identifiers found";
                            } catch {
                              return "Invalid JSON";
                            }
                          })()}
                        </div>
                      </div>
                    )}
                  </form>
                </div>
              </div>
            </div>

            {/* Footer */}
            <footer className="px-6 py-4 border-t border-base-200 bg-base-200/30 flex justify-end gap-3 shrink-0">
              <button
                type="button"
                onClick={() => setEditingBook(null)}
                className="btn btn-ghost btn-sm sm:btn-md rounded-xl"
              >
                {t("admin.cancel")}
              </button>
              <button
                type="submit"
                form="metadata-form"
                disabled={submitting}
                className="btn btn-primary btn-sm sm:btn-md px-6 gap-1.5 rounded-xl font-bold shadow-lg shadow-primary/20"
              >
                {submitting ? (
                  <Loader2 className="h-4 w-4 animate-spin" />
                ) : (
                  <Save className="h-4 w-4" />
                )}
                {t("admin.save")}
              </button>
            </footer>
          </div>
          <form method="dialog" className="modal-backdrop" onClick={() => setEditingBook(null)}>
            <button type="button">{t("common.close", "Close")}</button>
          </form>
        </dialog>
      )}

      {showUploadModal && (
        <Suspense fallback={null}>
          <UploadBooksModal
            open={showUploadModal}
            libraries={libraries}
            uploadLibraryId={uploadLibraryId}
            uploading={uploading}
            accept={BOOK_FILE_ACCEPT}
            onClose={() => setShowUploadModal(false)}
            onLibraryChange={setUploadLibraryId}
            onUploadFiles={handleUploadFiles}
          />
        </Suspense>
      )}

      {canImportCalibre && showCalibreModal && (
        <Suspense fallback={null}>
          <CalibreImportModal
            open={showCalibreModal}
            libraries={libraries}
            importing={calibreImportMutation.isPending}
            onClose={() => setShowCalibreModal(false)}
            onImport={(path, library_id) => {
              calibreImportMutation.mutate(
                { path, library_id: library_id || undefined },
                {
                  onSuccess: (data) => {
                    toast.success(
                      t("admin.calibre_import_success", {
                        count: data.imported_count,
                      }),
                    );
                    setShowCalibreModal(false);
                  },
                  onError: (err) => {
                    toast.error(err instanceof Error ? err.message : String(err));
                  },
                },
              );
            }}
          />
        </Suspense>
      )}

      {showLibraryModal && (
        <Suspense fallback={null}>
          <ManageLibrariesModal
            open={showLibraryModal}
            libraries={libraries}
            newLibraryName={newLibraryName}
            onClose={() => setShowLibraryModal(false)}
            onNameChange={setNewLibraryName}
            onCreate={handleCreateLibrary}
            onRename={(id, name) =>
              updateLibraryMutation.mutate(
                { id, name },
                {
                  onSuccess: () =>
                    toast.success(t("admin.library_renamed", "Library renamed")),
                },
              )
            }
            onDelete={setLibraryToDelete}
          />
        </Suspense>
      )}

      {bookToDelete && (
        <Suspense fallback={null}>
          <DeleteConfirmModal
            open={Boolean(bookToDelete)}
            title={t("admin.delete_book")}
            message={
              <>
                Are you sure you want to delete book{" "}
                <strong>{bookToDelete?.title}</strong>? This will permanently
                delete the EPUB file and all associated reading data from the
                server.
              </>
            }
            onClose={() => setBookToDelete(null)}
            onConfirm={() => {
              if (bookToDelete) {
                void store.deleteBook(bookToDelete.id);
                setBookToDelete(null);
              }
            }}
          />
        </Suspense>
      )}

      {libraryToDelete && (
        <Suspense fallback={null}>
          <DeleteConfirmModal
            open={Boolean(libraryToDelete)}
            title={t("admin.delete_library_title", "Delete library permanently")}
            expectedConfirmationText={libraryToDelete?.name}
            message={
              <div className="space-y-2.5">
                <p>
                  {t(
                    "admin.delete_library_confirm_msg",
                    "Are you sure you want to delete the library {{name}}?",
                    { name: libraryToDelete?.name },
                  )}
                </p>
                <div className="rounded-xl bg-error/10 border border-error/20 p-3 text-xs text-error font-medium leading-relaxed">
                  ⚠️{" "}
                  <strong>
                    {t("admin.danger_warning", "Danger warning:")}
                  </strong>{" "}
                  {t(
                    "admin.delete_library_danger_desc",
                    "This will permanently delete all books, chapters, files and reading data belonging to this library. This data CANNOT be recovered!",
                  )}
                </div>
              </div>
            }
            onClose={() => setLibraryToDelete(null)}
            onConfirm={() => {
              if (libraryToDelete) {
                deleteLibraryMutation.mutate(libraryToDelete.id, {
                  onSuccess: () => {
                    toast.success(
                      t(
                        "admin.library_delete_queued",
                        "Library deletion request received. The process is running in the background.",
                      ),
                    );
                    if (selectedLibraryId === libraryToDelete.id)
                      setSelectedLibraryId("");
                    if (uploadLibraryId === libraryToDelete.id)
                      setUploadLibraryId("");
                  },
                });
                setLibraryToDelete(null);
              }
            }}
          />
        </Suspense>
      )}

      {deleteFileId !== null && (
        <Suspense fallback={null}>
          <DeleteConfirmModal
            open={deleteFileId !== null}
            title={t("admin.delete_file", "Delete file format")}
            message={t(
              "admin.confirm_delete_file",
              "Are you sure you want to delete this file format?",
            )}
            onClose={() => setDeleteFileId(null)}
            onConfirm={() => {
              if (deleteFileId) {
                void deleteBookFile(deleteFileId);
                setDeleteFileId(null);
              }
            }}
          />
        </Suspense>
      )}

      {showBulkDeleteModal && (
        <Suspense fallback={null}>
          <BulkDeleteModal
            isOpen={showBulkDeleteModal}
            bookIds={selectedBookIds}
            onClose={() => setShowBulkDeleteModal(false)}
            onSuccess={() => {
              setSelectedBookIds([]);
            }}
          />
        </Suspense>
      )}

      {convertBook && (
        <Suspense fallback={null}>
          <ConvertBookModal
            open={!!convertBook}
            bookId={convertBook.id}
            files={convertBook.files || []}
            onClose={() => setConvertBook(null)}
          />
        </Suspense>
      )}

      {mergeBook && (
        <Suspense fallback={null}>
          <MergeAudiobookModal
            open={!!mergeBook}
            book_id={mergeBook.id!}
            title={mergeBook.title}
            files={mergeBook.files || []}
            onClose={() => setMergeBook(null)}
          />
        </Suspense>
      )}

      {showBulkConvertModal && (
        <Suspense fallback={null}>
          <BulkConvertModal
            open={showBulkConvertModal}
            books={selectedBooks}
            onClose={() => {
              setShowBulkConvertModal(false);
              setSelectedBookIds([]);
            }}
          />
        </Suspense>
      )}

      {showBulkEditModal && (
        <Suspense fallback={null}>
          <BulkEditMetadataModal
            isOpen={showBulkEditModal}
            books={selectedBooks}
            onClose={() => setShowBulkEditModal(false)}
            onSuccess={() => {
              setSelectedBookIds([]);
              void queryClient.invalidateQueries({ queryKey: ["books"] });
            }}
          />
        </Suspense>
      )}

      {doctorBook && (
        <Suspense fallback={null}>
          <BookDoctorModal
            bookId={doctorBook.id}
            bookTitle={doctorBook.title}
            isOpen={!!doctorBook}
            onClose={() => setDoctorBook(null)}
          />
        </Suspense>
      )}
    </div>
  );
}
