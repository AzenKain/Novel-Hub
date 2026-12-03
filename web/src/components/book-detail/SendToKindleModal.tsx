import React, { useEffect, useState } from "react";
import { createPortal } from "react-dom";
import { Cpu, Send, Smartphone, Tablet, X } from "lucide-react";
import {
  useDevicesQuery,
  usePushBookMutation,
  useSendBookToEmailMutation,
} from "@/hooks";
import { usePublicSettings } from "@/hooks/useSettings";
import type { Book, UserDevice } from "@/types";

type SendToKindleModalProps = {
  open: boolean;
  book: Book;
  t: (key: string, fallback: string) => string;
  onClose: () => void;
  onSuccess?: () => void;
};

function getDeviceIcon(type: string) {
  switch (type?.toLowerCase()) {
    case "kindle":
      return <Tablet className="h-4 w-4 text-warning" />;
    case "pocketbook":
      return <Smartphone className="h-4 w-4 text-info" />;
    case "koreader":
      return <Cpu className="h-4 w-4 text-success" />;
    default:
      return <Tablet className="h-4 w-4 text-primary" />;
  }
}

export const SendToKindleModal: React.FC<SendToKindleModalProps> = ({
  open,
  book,
  t,
  onClose,
  onSuccess,
}) => {
  const [activeTab, setActiveTab] = useState<"saved" | "manual">("saved");
  const [selectedDeviceId, setSelectedDeviceId] = useState<string>("");
  const [email, setEmail] = useState("");
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [successMsg, setSuccessMsg] = useState<string | null>(null);

  const publicSettings = usePublicSettings();
  const devicesQuery = useDevicesQuery(open);
  const sendEmailMutation = useSendBookToEmailMutation();
  const pushBookMutation = usePushBookMutation();

  useEffect(() => {
    if (!open) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [open, onClose]);

  if (!open) return null;

  const devices = devicesQuery.data || [];

  const handlePushToSavedDevice = (device: UserDevice) => {
    setErrorMsg(null);
    setSuccessMsg(null);
    setSelectedDeviceId(device.id);

    pushBookMutation.mutate(
      { bookId: book.id, deviceId: device.id },
      {
        onSuccess: () => {
          setSuccessMsg(
            t(
              "email.sent_success",
              `Book successfully dispatched to ${device.name}!`,
            ),
          );
          if (onSuccess) onSuccess();
          setTimeout(() => {
            onClose();
          }, 1800);
        },
        onError: (err: any) => {
          setErrorMsg(
            err?.message ||
              t("email.send_failed", "Failed to deliver book to device."),
          );
        },
      },
    );
  };

  const handleManualSend = (e: React.FormEvent) => {
    e.preventDefault();
    if (!email || !email.includes("@")) {
      setErrorMsg(t("email.invalid", "Please enter a valid email address"));
      return;
    }

    setErrorMsg(null);
    setSuccessMsg(null);

    sendEmailMutation.mutate(
      { book_id: book.id, recipientEmail: email },
      {
        onSuccess: () => {
          setSuccessMsg(
            t(
              "email.sent_success",
              "Book successfully dispatched to your email!",
            ),
          );
          if (onSuccess) onSuccess();
          setTimeout(() => {
            onClose();
          }, 1800);
        },
        onError: (err: any) => {
          setErrorMsg(
            err?.message ||
              t(
                "email.send_failed",
                "Failed to send email. Check SMTP configuration.",
              ),
          );
        },
      },
    );
  };

  const isLoading = sendEmailMutation.isPending || pushBookMutation.isPending;

  return createPortal(
    <div className="fixed inset-0 z-50 flex items-center justify-center p-4">
      <button
        type="button"
        className="absolute inset-0 bg-black/50"
        aria-label={t("common.close", "Close")}
        onClick={onClose}
      />
      <section
        role="dialog"
        aria-modal="true"
        aria-labelledby="send-kindle-title"
        className="relative z-10 w-full max-w-md max-h-[80dvh] sm:max-h-[85vh] flex flex-col rounded-2xl sm:rounded-3xl border border-base-300 bg-base-100 p-0 shadow-2xl overflow-hidden"
      >
        {/* Fixed Header */}
        <div className="px-4 sm:px-6 py-3.5 sm:py-4 border-b border-base-200 flex items-center justify-between gap-3 shrink-0 bg-base-100">
          <div className="flex items-center gap-2.5 min-w-0">
            <div className="grid h-9 w-9 place-items-center rounded-xl bg-primary/10 text-primary shrink-0">
              <Send className="h-4 w-4 sm:h-5 sm:w-5" aria-hidden="true" />
            </div>
            <div className="min-w-0">
              <h2 id="send-kindle-title" className="text-base sm:text-lg font-bold leading-tight truncate">
                {t("library.send_to_device", "Send to Device")}
              </h2>
              <p className="text-xs text-base-content/60 truncate mt-0.5">{book.title}</p>
            </div>
          </div>
          <button
            type="button"
            className="btn btn-ghost btn-circle btn-sm -mr-1.5 text-base-content/70 hover:text-base-content shrink-0"
            onClick={onClose}
            aria-label={t("common.close", "Close")}
          >
            <X className="w-4 h-4 sm:w-5 sm:h-5 stroke-[2.5]" />
          </button>
        </div>

        {/* Scrollable Body */}
        <div className="p-4 sm:p-6 overflow-y-auto flex-1 min-h-0 space-y-4">

        {/* Tab Selection */}
        <div role="tablist" className="flex border-b border-base-200 text-xs font-semibold">
          <button
            type="button"
            role="tab"
            aria-selected={activeTab === "saved"}
            className={`pb-2 px-3 border-b-2 transition-colors ${activeTab === "saved" ? "border-primary text-primary" : "border-transparent text-base-content/60 hover:text-base-content"}`}
            onClick={() => setActiveTab("saved")}
          >
            {t("device.saved_devices", "Saved Devices")} ({devices.length})
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={activeTab === "manual"}
            className={`pb-2 px-3 border-b-2 transition-colors ${activeTab === "manual" ? "border-primary text-primary" : "border-transparent text-base-content/60 hover:text-base-content"}`}
            onClick={() => setActiveTab("manual")}
          >
            {t("device.manual_email", "Manual Email")}
          </button>
        </div>

        {errorMsg && (
          <div className="alert alert-error text-xs py-2 px-3 rounded-lg">
            <span>{errorMsg}</span>
          </div>
        )}

        {successMsg && (
          <div className="alert alert-success text-xs py-2 px-3 rounded-lg">
            <span>{successMsg}</span>
          </div>
        )}

        {activeTab === "saved" && (
          <div className="space-y-2">
            {devices.length === 0 ? (
              <div className="text-center py-6 border border-dashed border-base-200 rounded-xl">
                <p className="text-xs text-base-content/60">
                  {t("device.no_devices", "No saved devices found.")}
                </p>
                <p className="text-[11px] text-base-content/40 mt-1">
                  {t(
                    "device.add_device_tip",
                    "Use Manual Email or register devices in settings.",
                  )}
                </p>
              </div>
            ) : (
              devices.map((device) => (
                <div
                  key={device.id}
                  className="flex items-center justify-between p-3 border border-base-200 rounded-xl hover:border-primary/40 bg-base-100 transition-all"
                >
                  <div className="flex items-center gap-2.5">
                    <div className="p-2 rounded-lg bg-base-200/60">
                      {getDeviceIcon(device.device_type)}
                    </div>
                    <div>
                      <div className="font-semibold text-xs text-base-content">
                        {device.name}
                      </div>
                      <div className="text-[10px] text-base-content/50 font-mono truncate max-w-45">
                        {device.target_address}
                      </div>
                    </div>
                  </div>
                  <button
                    className="btn btn-sm btn-primary rounded-lg text-xs gap-1.5"
                    disabled={isLoading}
                    onClick={() => handlePushToSavedDevice(device)}
                  >
                    {isLoading && selectedDeviceId === device.id ? (
                      <span className="loading loading-spinner loading-xs" />
                    ) : (
                      <Send className="h-3.5 w-3.5" />
                    )}
                    {t("device.push", "Push")}
                  </button>
                </div>
              ))
            )}
          </div>
        )}

        {activeTab === "manual" && (
          <form onSubmit={handleManualSend} className="space-y-4">
            {publicSettings?.smtp_enabled === false && (
              <div className="alert alert-warning text-xs py-2 px-3 rounded-lg">
                <span>
                  {t(
                    "email.smtp_disabled",
                    "SMTP server is not configured or disabled by administrator.",
                  )}
                </span>
              </div>
            )}
            <div>
              <label
                htmlFor="manual-kindle-email"
                className="block text-xs font-semibold uppercase tracking-wider text-base-content/70 mb-1"
              >
                {t("email.recipient_label", "Recipient Email Address")}
              </label>
              <input
                id="manual-kindle-email"
                type="email"
                placeholder="user@kindle.com"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                className="input input-bordered w-full text-xs"
                disabled={publicSettings?.smtp_enabled === false}
                required
              />
              <p className="mt-1.5 text-xs text-base-content/50">
                {t(
                  "email.kindle_tip",
                  "Enter your Kindle device email or personal email address.",
                )}
              </p>
            </div>

            <div className="flex justify-end gap-2 pt-2">
              <button
                type="button"
                className="btn btn-ghost text-xs"
                onClick={onClose}
                disabled={isLoading}
              >
                {t("admin.cancel", "Cancel")}
              </button>
              <button
                type="submit"
                className="btn btn-primary text-xs gap-2"
                disabled={isLoading || publicSettings?.smtp_enabled === false}
              >
                {isLoading ? (
                  <span className="loading loading-spinner loading-xs" />
                ) : (
                  <Send className="h-4 w-4" />
                )}
                {t("email.send_btn", "Send Book")}
              </button>
            </div>
          </form>
        )}
        </div>
      </section>
    </div>,
    document.body,
  );
};
