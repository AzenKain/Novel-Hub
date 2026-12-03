import React, { useState } from "react";
import { useTranslation } from "react-i18next";
import {
  Copy,
  Check,
  QrCode,
  RefreshCw,
  Server,
  Trash2,
  Eye,
  EyeOff,
  User,
  KeyRound,
  AlertTriangle,
} from "lucide-react";
import { toast } from "react-toastify";
import { CustomQRCode } from "@/components/common/CustomQRCode";
import { withBasePath } from "@/config/basePath";
import { ConfirmModal } from "@/components/common";
import {
  useKosyncSetupQuery,
  useRegenerateKosyncSetupMutation,
  useRevokeKosyncSetupMutation,
} from "@/hooks";
import { copyText } from "@/utils/clipboard";

export const KOReaderSyncCard: React.FC = () => {
  const { t } = useTranslation();
  const [copiedField, setCopiedField] = useState<string | null>(null);
  const [showQr, setShowQr] = useState<boolean>(false);
  const [showKey, setShowKey] = useState<boolean>(false);

  const { data: setup, isLoading, error } = useKosyncSetupQuery();
  const regenerate = useRegenerateKosyncSetupMutation();
  const revoke = useRevokeKosyncSetupMutation();

  const [confirmState, setConfirmState] = useState<{
    open: boolean;
    title: string;
    message: string;
    onConfirm: () => void;
    variant: "warning" | "danger" | "info" | "success";
  }>({
    open: false,
    title: "",
    message: "",
    onConfirm: () => {},
    variant: "info",
  });

  const serverUrl =
    setup?.server_url ??
    `${window.location.origin}${withBasePath("/api/v1/sync/koreader")}`;
  const username = setup?.username ?? "";
  const syncKey = setup?.sync_key ?? "";
  const isConfigured = Boolean(setup?.configured && syncKey);

  const copyToClipboard = (value: string, fieldKey: string) => {
    if (!value) return;
    copyText(value).then((success) => {
      if (success) {
        setCopiedField(fieldKey);
        toast.success(t("common.copied", "Copied to clipboard!"));
        setTimeout(() => setCopiedField(null), 2000);
      }
    });
  };

  const handleRegenerate = () => {
    setConfirmState({
      open: true,
      title: t("koreader.regenerate_confirm_title", "Regenerate Sync Password"),
      message: t(
        "koreader.regenerate_confirm",
        "This invalidates the current KOReader sync password on all connected devices. Continue?",
      ),
      variant: "warning",
      onConfirm: () => {
        setConfirmState((prev) => ({ ...prev, open: false }));
        regenerate.mutate(undefined, {
          onSuccess: () => {
            setShowKey(true);
            toast.success(
              t(
                "koreader.regenerate_success",
                "New KOReader sync password generated. Update your device.",
              ),
            );
          },
          onError: (err) =>
            toast.error(
              err.message ||
                t(
                  "koreader.regenerate_error",
                  "Failed to regenerate KOReader sync credentials",
                ),
            ),
        });
      },
    });
  };

  const handleRevoke = () => {
    setConfirmState({
      open: true,
      title: t("koreader.revoke_confirm_title", "Revoke KOReader Sync"),
      message: t(
        "koreader.revoke_confirm",
        "This stops all KOReader devices from syncing until you generate a new sync password. Continue?",
      ),
      variant: "danger",
      onConfirm: () => {
        setConfirmState((prev) => ({ ...prev, open: false }));
        revoke.mutate(undefined, {
          onSuccess: () => {
            setShowKey(false);
            toast.success(
              t("koreader.revoke_success", "KOReader sync credentials revoked."),
            );
          },
          onError: (err) =>
            toast.error(
              err.message ||
                t(
                  "koreader.revoke_error",
                  "Failed to revoke KOReader sync credentials",
                ),
            ),
        });
      },
    });
  };

  return (
    <div className="rounded-2xl border border-base-300 bg-base-100 p-6 shadow-sm space-y-4">
      <div className="flex items-start gap-3 border-b border-base-200 pb-3">
        <div className="w-10 h-10 shrink-0 aspect-square grid place-items-center rounded-xl bg-info/10 text-info mt-0.5">
          <RefreshCw className="h-5 w-5" />
        </div>
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-2 mb-1">
            <h3 className="text-base font-bold leading-tight text-base-content">
              {t("koreader.title", "KOReader 2-Way Progress Sync (Kosync)")}
            </h3>
            {isConfigured ? (
              <span className="badge badge-info badge-sm shrink-0 font-medium whitespace-nowrap">
                {t("common.active", "Active")}
              </span>
            ) : (
              <span className="badge badge-ghost badge-sm shrink-0 font-medium whitespace-nowrap">
                {t("koreader.not_configured", "Not set up")}
              </span>
            )}
          </div>
          <p className="text-xs text-base-content/60 leading-relaxed">
            {t(
              "koreader.subtitle",
              "Real-time two-way reading progress synchronization between KOReader devices and NovelHub.",
            )}
          </p>
        </div>
      </div>

      {error && (
        <div className="alert alert-error text-xs">
          <span>
            {t(
              "koreader.load_error",
              "Could not load your KOReader sync credentials.",
            )}
          </span>
        </div>
      )}

      {setup?.is_local_address && (
        <div className="alert alert-warning text-xs">
          <AlertTriangle className="h-4 w-4 shrink-0" />
          <span>
            {t(
              "koreader.local_address_warning",
              "This URL points at localhost, which an e-reader cannot reach. Set Server URL under Admin → Settings to an address on your network.",
            )}
          </span>
        </div>
      )}

      <div className="space-y-3">
        {/* Kosync Server URL */}
        <div>
          <div className="flex items-center justify-between mb-1">
            <label className="text-xs font-bold uppercase tracking-wider text-base-content/70 flex items-center gap-1.5">
              <Server className="h-3.5 w-3.5 text-info" />
              {t("koreader.sync_url_label", "Kosync Progress Sync Server URL")}
            </label>
          </div>
          <div className="flex gap-2">
            <input
              type="text"
              readOnly
              value={isLoading ? t("common.loading", "Loading...") : serverUrl}
              className="input input-sm input-bordered font-mono text-xs flex-1 bg-base-200/50"
            />
            <button
              type="button"
              onClick={() => copyToClipboard(serverUrl, "url")}
              className="btn btn-sm btn-outline gap-1 px-3"
            >
              {copiedField === "url" ? (
                <Check className="h-4 w-4 text-success" />
              ) : (
                <Copy className="h-4 w-4" />
              )}
              <span className="hidden sm:inline">
                {t("common.copy", "Copy")}
              </span>
            </button>
            <button
              type="button"
              onClick={() => setShowQr(!showQr)}
              className={`btn btn-sm ${showQr ? "btn-info" : "btn-outline"} px-3`}
              title={t("opds.show_qr", "Show QR Code")}
            >
              <QrCode className="h-4 w-4" />
            </button>
          </div>
          {showQr && (
            <div className="mt-3 p-4 bg-base-200/40 rounded-xl flex flex-col items-center justify-center gap-2 border border-base-200">
              <CustomQRCode value={serverUrl} size={160} />
              <span className="text-[11px] font-mono text-base-content/60 text-center break-all">
                {serverUrl}
              </span>
            </div>
          )}
        </div>

        {/* Kosync Username */}
        <div>
          <label className="text-xs font-bold uppercase tracking-wider text-base-content/70 flex items-center gap-1.5 mb-1">
            <User className="h-3.5 w-3.5 text-info" />
            {t("koreader.username_label", "KOReader Username")}
          </label>
          <div className="flex gap-2">
            <input
              type="text"
              readOnly
              value={isLoading ? t("common.loading", "Loading...") : username}
              placeholder={t("koreader.not_configured", "Not set up")}
              className="input input-sm input-bordered font-mono text-xs flex-1 bg-base-200/50"
            />
            <button
              type="button"
              disabled={!username}
              onClick={() => copyToClipboard(username, "username")}
              className="btn btn-sm btn-outline gap-1 px-3"
            >
              {copiedField === "username" ? (
                <Check className="h-4 w-4 text-success" />
              ) : (
                <Copy className="h-4 w-4" />
              )}
              <span className="hidden sm:inline">
                {t("common.copy", "Copy")}
              </span>
            </button>
          </div>
        </div>

        {/* Kosync Dedicated Sync Password */}
        <div>
          <label className="text-xs font-bold uppercase tracking-wider text-base-content/70 flex items-center gap-1.5 mb-1">
            <KeyRound className="h-3.5 w-3.5 text-info" />
            {t("koreader.sync_key_label", "KOReader Sync Password")}
          </label>
          <div className="flex gap-2">
            <input
              type={showKey ? "text" : "password"}
              readOnly
              value={syncKey}
              placeholder={
                isLoading
                  ? t("common.loading", "Loading...")
                  : t("koreader.not_configured", "Not set up")
              }
              className="input input-sm input-bordered font-mono text-xs flex-1 bg-base-200/50"
            />
            <button
              type="button"
              disabled={!syncKey}
              onClick={() => setShowKey((prev) => !prev)}
              className="btn btn-sm btn-outline px-3"
              title={
                showKey
                  ? t("koreader.hide_key", "Hide Sync Password")
                  : t("koreader.show_key", "Show Sync Password")
              }
            >
              {showKey ? (
                <EyeOff className="h-4 w-4" />
              ) : (
                <Eye className="h-4 w-4" />
              )}
            </button>
            <button
              type="button"
              disabled={!syncKey}
              onClick={() => copyToClipboard(syncKey, "syncKey")}
              className="btn btn-sm btn-outline gap-1 px-3"
            >
              {copiedField === "syncKey" ? (
                <Check className="h-4 w-4 text-success" />
              ) : (
                <Copy className="h-4 w-4" />
              )}
              <span className="hidden sm:inline">
                {t("common.copy", "Copy")}
              </span>
            </button>
          </div>
          <p className="mt-1 text-[11px] text-base-content/60">
            {t(
              "koreader.sync_key_hint",
              "Use this dedicated sync password in KOReader instead of your main NovelHub password.",
            )}
          </p>
        </div>

        <div className="flex flex-wrap gap-2 pt-1">
          <button
            type="button"
            onClick={handleRegenerate}
            disabled={regenerate.isPending}
            className="btn btn-outline btn-sm gap-2"
          >
            <RefreshCw
              className={`h-4 w-4 ${regenerate.isPending ? "animate-spin" : ""}`}
            />
            {isConfigured
              ? t("koreader.regenerate", "Regenerate Sync Password")
              : t("koreader.generate", "Generate Sync Password")}
          </button>
          <button
            type="button"
            onClick={handleRevoke}
            disabled={revoke.isPending || !isConfigured}
            className="btn btn-outline btn-error btn-sm gap-2"
          >
            <Trash2 className="h-4 w-4" />
            {t("koreader.revoke", "Revoke")}
          </button>
        </div>

        {/* Quick Guide */}
        <div className="rounded-xl bg-base-200/40 p-4 text-xs space-y-1.5 border border-base-200">
          <p className="font-bold text-base-content/80">
            {t("koreader.guide_title", "How to configure on KOReader:")}
          </p>
          <ul className="list-disc list-inside space-y-1 text-base-content/70">
            <li>
              {t(
                "koreader.step1",
                "Open top menu in KOReader -> Go to Settings (gear icon) -> Select 'Progress sync' (Kosync).",
              )}
            </li>
            <li>
              {t(
                "koreader.step2",
                "Enable 'Progress sync' -> Tap 'Custom server' -> Enter the Sync Server URL above.",
              )}
            </li>
            <li>
              {t(
                "koreader.step3",
                "Choose 'Login' (not Register) and enter the KOReader Username and Sync Password shown above.",
              )}
            </li>
          </ul>
        </div>
      </div>

      <ConfirmModal
        open={confirmState.open}
        title={confirmState.title}
        message={confirmState.message}
        onClose={() => setConfirmState((prev) => ({ ...prev, open: false }))}
        onConfirm={confirmState.onConfirm}
        variant={confirmState.variant}
        loading={regenerate.isPending || revoke.isPending}
      />
    </div>
  );
};
