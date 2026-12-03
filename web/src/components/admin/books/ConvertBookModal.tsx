import React, { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "react-toastify";
import { FileText, X, Loader2 } from "lucide-react";

import { useConvertBookMutation, useConvertTargetsQuery } from "@/hooks";
import { fileNameFromPath } from "@/lib/bookDetail";
import {
  DEFAULT_CONVERT_TARGETS,
  isConvertibleBookFile,
  normalizeBookFormat,
  type BookFile,
} from "@/types";

type ConvertBookModalProps = {
  open: boolean;
  bookId: string;
  files: BookFile[];
  initialFileId?: string;
  onClose: () => void;
};

function pickFallbackTarget(targets: string[], sourceFormat: string): string {
  return targets.find((fmt) => fmt !== sourceFormat) || targets[0] || "epub";
}

export const ConvertBookModal: React.FC<ConvertBookModalProps> = ({
  open,
  bookId,
  files,
  initialFileId,
  onClose,
}) => {
  const { t } = useTranslation();
  const convertMutation = useConvertBookMutation();
  const { data: convertTargets = [...DEFAULT_CONVERT_TARGETS] } =
    useConvertTargetsQuery();

  const convertibleFiles = useMemo(
    () => files.filter(isConvertibleBookFile),
    [files],
  );

  const [selectedFileId, setSelectedFileId] = useState(() => {
    if (
      initialFileId &&
      convertibleFiles.some((file) => file.id === initialFileId)
    ) {
      return initialFileId;
    }
    return convertibleFiles[0]?.id || "";
  });

  const initialSourceFormat = useMemo(() => {
    const initialFile = convertibleFiles.find((f) => f.id === selectedFileId);
    return normalizeBookFormat(initialFile?.format);
  }, [convertibleFiles, selectedFileId]);

  const [targetFormat, setTargetFormat] = useState(() =>
    pickFallbackTarget(convertTargets, initialSourceFormat),
  );
  const [overwriteChecked, setOverwriteChecked] = useState(false);

  const selectedFile = useMemo(
    () => convertibleFiles.find((file) => file.id === selectedFileId),
    [convertibleFiles, selectedFileId],
  );
  const sourceFormat = normalizeBookFormat(selectedFile?.format);
  const isSameFormat = sourceFormat !== "" && targetFormat === sourceFormat;

  const hasDuplicateFormat =
    !isSameFormat &&
    files.some((file) => normalizeBookFormat(file.format) === targetFormat);

  const handleSourceFileChange = (nextFileId: string) => {
    setSelectedFileId(nextFileId);
    const nextFile = convertibleFiles.find((file) => file.id === nextFileId);
    const nextSourceFmt = normalizeBookFormat(nextFile?.format);
    if (targetFormat === nextSourceFmt) {
      setTargetFormat(pickFallbackTarget(convertTargets, nextSourceFmt));
    }
    setOverwriteChecked(false);
  };

  const handleFormatChange = (format: string) => {
    if (format === sourceFormat) return;
    setTargetFormat(format);
    setOverwriteChecked(false);
  };

  if (!open) return null;

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!selectedFileId || isSameFormat) {
      toast.error(t("book.convert_no_file", "Please select a file to convert"));
      return;
    }
    if (hasDuplicateFormat && !overwriteChecked) {
      toast.error(
        t(
          "book.convert_no_overwrite_confirm",
          "Please confirm replacing the existing file",
        ),
      );
      return;
    }

    convertMutation.mutate(
      {
        id: bookId,
        payload: { file_id: selectedFileId, target_format: targetFormat },
      },
      {
        onSuccess: (res) => {
          const jobId = res.data?.job_id;
          toast.success(
            jobId
              ? t("book.convert_queued", "Conversion queued (job {{job_id}})", {
                  job_id: jobId,
                })
              : t("book.convert_done", "Conversion finished"),
          );
          onClose();
        },
        onError: (err) => {
          toast.error(
            err instanceof Error
              ? err.message
              : t("book.convert_failed", "Conversion failed"),
          );
        },
      },
    );
  };

  return (
    <dialog className="modal modal-open">
      <div className="modal-box max-w-md max-h-[80dvh] sm:max-h-[85vh] p-0 overflow-hidden flex flex-col">
        <div className="px-4 sm:px-6 py-3.5 sm:py-4 border-b border-base-200 flex items-center justify-between gap-3 shrink-0 bg-base-100">
          <h3 className="text-lg font-semibold flex items-center gap-2 leading-tight">
            <FileText className="w-5 h-5 text-primary shrink-0" />
            <span>{t("book.convert_title", "Convert Book Format")}</span>
          </h3>
          <button
            type="button"
            className="btn btn-ghost btn-circle btn-sm -mr-1.5 text-base-content/70 hover:text-base-content shrink-0"
            onClick={onClose}
            aria-label={t("common.close", "Close")}
          >
            <X className="w-4 h-4 sm:w-5 sm:h-5 stroke-[2.5]" />
          </button>
        </div>

        <form onSubmit={handleSubmit} className="p-4 sm:p-6 overflow-y-auto flex-1 min-h-0 space-y-4">
          {convertibleFiles.length === 0 ? (
            <div className="alert bg-base-200 text-sm text-base-content/80">
              <span>{t("book.no_files_convert", "No files available to convert")}</span>
            </div>
          ) : (
            <>
              <div>
                <label className="label label-text">
                  {t("book.select_source_file", "Source file")}
                </label>
                <select
                  className="select select-bordered w-full font-medium"
                  aria-label={t("book.select_source_file", "Source file")}
                  value={selectedFileId}
                  onChange={(e) => handleSourceFileChange(e.target.value)}
                >
                  {convertibleFiles.map((file) => (
                    <option key={file.id} value={file.id}>
                      {fileNameFromPath(file.path)} ({file.format.toUpperCase()})
                    </option>
                  ))}
                </select>
              </div>

              <div>
                <label className="label label-text">
                  {t("book.select_target_format", "Target format")}
                </label>
                <div className="grid grid-cols-3 gap-2">
                  {convertTargets.map((target) => {
                    const disabled = target === sourceFormat;
                    const isActive = targetFormat === target && !disabled;
                    return (
                      <button
                        key={target}
                        type="button"
                        disabled={disabled}
                        onClick={() => handleFormatChange(target)}
                        className={`btn btn-md font-bold uppercase transition-all duration-200 ${
                          isActive
                            ? "btn-primary shadow-md border-primary"
                            : "btn-outline btn-ghost border-base-300 hover:border-primary/50"
                        }`}
                      >
                        {target}
                      </button>
                    );
                  })}
                </div>
              </div>

              {hasDuplicateFormat && (
                <div className="alert bg-warning/10 border border-warning/30 text-xs p-3 flex flex-col items-start gap-2 rounded-lg">
                  <div className="flex items-start gap-2 text-base-content">
                    <span className="font-bold text-warning">
                      ⚠️ {t("common.warning", "Warning")}
                    </span>
                    <span>
                      {t(
                        "book.convert_replace_warning",
                        "This book already has a {{format}} file. Proceeding will replace the existing file.",
                        { format: targetFormat.toUpperCase() },
                      )}
                    </span>
                  </div>
                  <label className="flex items-center gap-2 cursor-pointer mt-1 font-semibold select-none text-base-content">
                    <input
                      type="checkbox"
                      className="checkbox checkbox-xs checkbox-warning"
                      checked={overwriteChecked}
                      onChange={(e) => setOverwriteChecked(e.target.checked)}
                    />
                    <span>
                      {t(
                        "book.convert_confirm_replace",
                        "Yes, replace the existing file",
                      )}
                    </span>
                  </label>
                </div>
              )}
            </>
          )}

          <div className="modal-action border-t border-base-200 pt-4 mt-6">
            <button type="button" className="btn btn-ghost" onClick={onClose}>
              {t("common.cancel")}
            </button>
            <button
              type="submit"
              className="btn btn-primary min-w-[120px]"
              disabled={
                convertMutation.isPending ||
                convertibleFiles.length === 0 ||
                !selectedFileId ||
                isSameFormat ||
                (hasDuplicateFormat && !overwriteChecked)
              }
            >
              {convertMutation.isPending ? (
                <>
                  <Loader2 className="w-4 h-4 animate-spin mr-2" />
                  {t("common.loading", "Loading...")}
                </>
              ) : (
                t("book.start_conversion", "Start conversion")
              )}
            </button>
          </div>
        </form>
      </div>
    </dialog>
  );
};
