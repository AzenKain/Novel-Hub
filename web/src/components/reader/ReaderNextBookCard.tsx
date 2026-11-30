import React from "react";
import { BookOpen, ChevronRight } from "lucide-react";

import { getMediaUrl } from "@/config/api";
import type { ReaderNextBookCardProps } from "@/types";

/**
 * Renders end-of-chapter handoff controls to the next entry in the active read list
 * or the next volume in the series.
 */
export const ReaderNextBookCard: React.FC<ReaderNextBookCardProps> = ({
  t,
  nextInReadList,
  nextInSeries,
  onGoToNextInReadList,
  onGoToNextInSeries,
}) => {
  if (nextInReadList) {
    return (
      <button
        className="reader-action-btn btn btn-sm mx-auto mt-6 flex gap-1.5 rounded-xl"
        onClick={onGoToNextInReadList}
      >
        {t("reader.readlist_next", "Next: {{title}}", {
          title: nextInReadList.title,
        })}
      </button>
    );
  }

  if (!nextInSeries) {
    return null;
  }

  return (
    <div className="mx-auto mt-8 flex max-w-md flex-col items-center gap-3 rounded-2xl border border-(--reader-ui-border) bg-(--reader-ui-surface-strong) text-(--reader-ui-text) p-5 shadow-sm text-center">
      <p className="text-xs font-bold uppercase tracking-wider text-(--reader-ui-accent)">
        {t("reader.series_next_label", "Next Volume in Series")}
      </p>
      <div className="flex items-center gap-3.5 w-full text-left bg-(--reader-ui-soft) p-3 rounded-xl border border-(--reader-ui-border)">
        {nextInSeries.cover_url ? (
          <img
            src={getMediaUrl(nextInSeries.cover_url)}
            alt={nextInSeries.title}
            className="h-16 aspect-[3/4.2] rounded-lg object-cover bg-black/10 shrink-0 shadow-2xs"
          />
        ) : (
          <div className="h-16 aspect-[3/4.2] rounded-lg bg-(--reader-ui-accent-soft) grid place-items-center text-(--reader-ui-accent) shrink-0">
            <BookOpen className="w-6 h-6" />
          </div>
        )}
        <div className="min-w-0 flex-1">
          <p className="text-sm font-bold text-(--reader-ui-text) truncate">
            {nextInSeries.title}
          </p>
          <p className="text-xs text-(--reader-ui-muted) truncate mt-0.5">
            {nextInSeries.series_name}{" "}
            {nextInSeries.series_index ? `#${nextInSeries.series_index}` : ""}
          </p>
        </div>
      </div>
      <button
        className="reader-action-btn btn btn-sm w-full gap-2 rounded-xl mt-1"
        onClick={onGoToNextInSeries}
      >
        <BookOpen className="w-4 h-4" />
        {t("reader.read_next_volume", "Read Next Volume")}
        <ChevronRight className="w-4 h-4" />
      </button>
    </div>
  );
};
