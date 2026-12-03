import React from "react";
import { useTranslation } from "react-i18next";
import { GripVertical, Edit2, Trash2, PinOff } from "lucide-react";
import {
  useSmartFilterBooksQuery,
  usePinSmartFilterHomeMutation,
} from "@/hooks";
import { HorizontalBookShelf } from "./HorizontalBookShelf";
import type { SmartFilter, Book } from "@/types";

interface SmartFilterShelfProps {
  filter: SmartFilter;
  onEdit: (filter: SmartFilter) => void;
  onDelete: (id: string) => void;
  onBookClick: (book: Book) => void;
  onDragStart: (e: React.DragEvent<HTMLDivElement>) => void;
  onDragOver: (e: React.DragEvent<HTMLDivElement>) => void;
  onDrop: (e: React.DragEvent<HTMLDivElement>) => void;
}

export const SmartFilterShelf: React.FC<SmartFilterShelfProps> = ({
  filter,
  onEdit,
  onDelete,
  onBookClick,
  onDragStart,
  onDragOver,
  onDrop,
}) => {
  const { t } = useTranslation();
  const { data: books = [], isLoading } = useSmartFilterBooksQuery(
    filter.id,
    undefined,
    12,
  );
  const pinHomeMutation = usePinSmartFilterHomeMutation();

  const handleUnpin = (e: React.MouseEvent) => {
    e.stopPropagation();
    pinHomeMutation.mutate({ id: filter.id, isPinned: false });
  };

  return (
    <div
      draggable
      onDragStart={onDragStart}
      onDragOver={onDragOver}
      onDrop={onDrop}
      className="group/shelf rounded-2xl bg-base-100 shadow-sm border border-base-200 p-3 sm:p-5 transition-all hover:border-primary/30"
    >
      {isLoading ? (
        <div className="flex gap-3 sm:gap-4 overflow-hidden pb-1 min-h-80">
          {Array.from({ length: 5 }).map((_, i) => (
            <div key={i} className="w-36 sm:w-44 shrink-0 flex flex-col gap-2">
              <div className="aspect-[3/4.12] w-full rounded-xl animate-shimmer" />
              <div className="h-3.5 w-4/5 rounded-md animate-shimmer" />
              <div className="h-3 w-1/2 rounded-md animate-shimmer opacity-70" />
            </div>
          ))}
        </div>
      ) : (
        <HorizontalBookShelf
          noCard
          title={filter.name}
          subtitle={t(
            "library.smart_filter_shelf_desc",
            "Dynamic custom shelf",
          )}
          icon={
            <div className="cursor-grab active:cursor-grabbing p-1 text-base-content/40 hover:text-base-content/75 transition-colors">
              <GripVertical className="h-5 w-5 shrink-0" aria-hidden="true" />
            </div>
          }
          headerActions={
            <div className="flex items-center gap-1 opacity-100 sm:opacity-0 sm:group-hover/shelf:opacity-100 focus-within:opacity-100 transition-opacity">
              <button
                type="button"
                onClick={() => onEdit(filter)}
                className="btn btn-ghost btn-xs btn-square text-base-content/65 cursor-pointer"
                title={t("common.edit", "Edit")}
                aria-label={t("common.edit", "Edit")}
              >
                <Edit2 className="w-3.5 h-3.5" aria-hidden="true" />
              </button>
              <button
                type="button"
                onClick={handleUnpin}
                className="btn btn-ghost btn-xs btn-square text-base-content/65 cursor-pointer"
                title={t("library.unpin_home", "Unpin from homepage")}
                aria-label={t("library.unpin_home", "Unpin from homepage")}
              >
                <PinOff className="w-3.5 h-3.5" aria-hidden="true" />
              </button>
              <button
                type="button"
                onClick={() => onDelete(filter.id)}
                className="btn btn-ghost btn-xs btn-square text-error cursor-pointer"
                title={t("common.delete", "Delete")}
                aria-label={t("common.delete", "Delete")}
              >
                <Trash2 className="w-3.5 h-3.5" aria-hidden="true" />
              </button>
            </div>
          }
          books={books}
          onBookClick={onBookClick}
          emptyMessage={t(
            "library.no_matching_books",
            "No books matching this filter.",
          )}
        />
      )}
    </div>
  );
};
