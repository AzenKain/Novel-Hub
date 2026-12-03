import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "react-toastify";
import { Globe, Lock, Trash2, UserPlus, Users, X } from "lucide-react";

import type { ClubMember, ClubMemberRole, VisibilityMode } from "@/types";
import {
  useCollectionMembersQuery,
  useRemoveCollectionMemberMutation,
  useUpsertCollectionMemberMutation,
} from "@/hooks/useLibraryQueries";
import {
  useReadListMembersQuery,
  useRemoveReadListMemberMutation,
  useUpsertReadListMemberMutation,
} from "@/hooks/useReadListQueries";
import { useAuthStore } from "@/stores";

interface ClubSharingModalProps {
  isOpen: boolean;
  onClose: () => void;
  kind: "collection" | "read_list";
  itemId?: string;
  initialName: string;
  initialDescription?: string;
  initialVisibility?: VisibilityMode;
  initialShareHighlights?: boolean;
  accessRole?: ClubMemberRole;
  isSubmitting?: boolean;
  onSaveSettings: (payload: {
    name: string;
    description: string;
    visibility: VisibilityMode;
    share_highlights: boolean;
  }) => Promise<void> | void;
}

export function ClubSharingModal({
  isOpen,
  onClose,
  kind,
  itemId,
  initialName,
  initialDescription = "",
  initialVisibility = "private",
  initialShareHighlights = false,
  accessRole = "owner",
  isSubmitting = false,
  onSaveSettings,
}: ClubSharingModalProps) {
  const { t } = useTranslation();
  const currentUser = useAuthStore((s) => s.user);
  const [name, setName] = useState(initialName);
  const [description, setDescription] = useState(initialDescription);
  const [visibility, setVisibility] = useState<VisibilityMode>(
    initialVisibility || "private",
  );
  const [shareHighlights, setShareHighlights] = useState(
    Boolean(initialShareHighlights),
  );
  const [inviteEmail, setInviteEmail] = useState("");
  const [inviteRole, setInviteRole] = useState<"member" | "editor">("member");

  useEffect(() => {
    if (!isOpen) return;
    setName(initialName);
    setDescription(initialDescription || "");
    setVisibility(initialVisibility || "private");
    setShareHighlights(Boolean(initialShareHighlights));
    setInviteEmail("");
    setInviteRole("member");
  }, [
    isOpen,
    initialName,
    initialDescription,
    initialVisibility,
    initialShareHighlights,
  ]);

  const canManage = accessRole === "owner" || accessRole === "editor";
  const isOwner = accessRole === "owner";

  const collectionMembersQuery = useCollectionMembersQuery(
    kind === "collection" ? itemId : undefined,
    isOpen && Boolean(itemId),
  );
  const readListMembersQuery = useReadListMembersQuery(
    kind === "read_list" ? itemId : undefined,
    isOpen && Boolean(itemId),
  );

  const upsertCollectionMember = useUpsertCollectionMemberMutation();
  const removeCollectionMember = useRemoveCollectionMemberMutation();
  const upsertReadListMember = useUpsertReadListMemberMutation();
  const removeReadListMember = useRemoveReadListMemberMutation();

  const members: ClubMember[] =
    kind === "collection"
      ? collectionMembersQuery.data || []
      : readListMembersQuery.data || [];
  const membersLoading =
    kind === "collection"
      ? collectionMembersQuery.isLoading
      : readListMembersQuery.isLoading;

  const handleSave = async () => {
    if (!name.trim() || isSubmitting) return;
    await onSaveSettings({
      name: name.trim(),
      description: description.trim(),
      visibility,
      share_highlights: shareHighlights,
    });
  };

  const handleInvite = async () => {
    if (!itemId || !inviteEmail.trim()) return;
    try {
      const payload = { email: inviteEmail.trim(), role: inviteRole };
      if (kind === "collection") {
        await upsertCollectionMember.mutateAsync({ id: itemId, payload });
      } else {
        await upsertReadListMember.mutateAsync({ id: itemId, payload });
      }
      setInviteEmail("");
      toast.success(
        t("library.club_member_added", "Member added to book club"),
      );
    } catch (err) {
      toast.error(
        err instanceof Error
          ? err.message
          : t("library.club_member_add_failed", "Failed to add member"),
      );
    }
  };

  const handleRoleChange = async (
    member: ClubMember,
    nextRole: "member" | "editor" | "viewer",
  ) => {
    if (!itemId) return;
    try {
      const payload = { user_id: member.user_id, role: nextRole };
      if (kind === "collection") {
        await upsertCollectionMember.mutateAsync({ id: itemId, payload });
      } else {
        await upsertReadListMember.mutateAsync({ id: itemId, payload });
      }
      toast.success(t("library.club_role_updated", "Member role updated"));
    } catch (err) {
      toast.error(
        err instanceof Error
          ? err.message
          : t("library.club_role_update_failed", "Failed to update role"),
      );
    }
  };

  const handleRemove = async (memberUserId: string) => {
    if (!itemId) return;
    try {
      if (kind === "collection") {
        await removeCollectionMember.mutateAsync({ id: itemId, memberUserId });
      } else {
        await removeReadListMember.mutateAsync({ id: itemId, memberUserId });
      }
      toast.success(t("library.club_member_removed", "Member removed"));
    } catch (err) {
      toast.error(
        err instanceof Error
          ? err.message
          : t("library.club_member_remove_failed", "Failed to remove member"),
      );
    }
  };

  if (!isOpen) return null;

  return (
    <dialog className="modal modal-open">
      <div className="modal-box w-[95vw] sm:w-full max-w-xl max-h-[90dvh] overflow-y-auto bg-base-100 border border-base-300 shadow-2xl space-y-4">
        <div className="flex items-center justify-between">
          <h3 className="text-lg font-bold flex items-center gap-2">
            <Users className="w-5 h-5 text-primary" />
            {itemId
              ? t("library.club_settings_title", "Sharing & Book Club Settings")
              : t("library.club_create_title", "Create Shared List / Club")}
          </h3>
          <button
            type="button"
            className="btn btn-sm btn-circle btn-ghost"
            onClick={onClose}
            aria-label={t("common.close", "Close")}
          >
            <X className="w-4 h-4" />
          </button>
        </div>

        <div className="space-y-3">
          <div className="form-control">
            <label htmlFor="club-name-input" className="label py-1">
              <span className="label-text text-xs font-medium">
                {t("common.name", "Name")}
              </span>
            </label>
            <input
              id="club-name-input"
              type="text"
              className="input input-bordered input-sm w-full"
              value={name}
              onChange={(e) => setName(e.target.value)}
              disabled={!canManage}
              autoFocus
            />
          </div>

          <div className="form-control">
            <label htmlFor="club-desc-input" className="label py-1">
              <span className="label-text text-xs font-medium">
                {t("common.description", "Description")}
              </span>
            </label>
            <textarea
              id="club-desc-input"
              className="textarea textarea-bordered textarea-sm w-full"
              rows={2}
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              disabled={!canManage}
              placeholder={t(
                "library.club_description_placeholder",
                "Optional reading club notes or topic...",
              )}
            />
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div className="form-control">
              <label htmlFor="club-visibility-select" className="label py-1">
                <span className="label-text text-xs font-medium">
                  {t("library.visibility_label", "Visibility")}
                </span>
              </label>
              <select
                id="club-visibility-select"
                className="select select-bordered select-sm w-full"
                value={visibility}
                onChange={(e) =>
                  setVisibility(e.target.value as VisibilityMode)
                }
                disabled={!isOwner}
              >
                <option value="private">
                  {t("library.visibility_private", "Private (Only me)")}
                </option>
                <option value="shared">
                  {t(
                    "library.visibility_shared",
                    "Shared Club (Invited members)",
                  )}
                </option>
                <option value="public">
                  {t("library.visibility_public", "Public (All signed-in users)")}
                </option>
              </select>
            </div>

            <div className="form-control justify-end">
              <label className="label cursor-pointer justify-start gap-2 py-2">
                <input
                  type="checkbox"
                  className="checkbox checkbox-sm checkbox-primary"
                  checked={shareHighlights}
                  onChange={(e) => setShareHighlights(e.target.checked)}
                  disabled={!canManage}
                />
                <span className="label-text text-xs font-medium">
                  {t(
                    "library.club_share_highlights",
                    "Share highlights among members",
                  )}
                </span>
              </label>
            </div>
          </div>

          <div className="text-[11px] text-base-content/60 flex items-center gap-1.5">
            {visibility === "public" ? (
              <Globe className="w-3.5 h-3.5 text-success shrink-0" />
            ) : visibility === "shared" ? (
              <Users className="w-3.5 h-3.5 text-primary shrink-0" />
            ) : (
              <Lock className="w-3.5 h-3.5 text-base-content/50 shrink-0" />
            )}
            <span>
              {visibility === "public"
                ? t(
                    "library.visibility_public_hint",
                    "Anyone in this NovelHub instance can browse this list.",
                  )
                : visibility === "shared"
                  ? t(
                      "library.visibility_shared_hint",
                      "Only invited club members can access and collaborate.",
                    )
                  : t(
                      "library.visibility_private_hint",
                      "Only you can see this list.",
                    )}
            </span>
          </div>
        </div>

        {itemId && (
          <div className="border-t border-base-200 pt-3 space-y-2.5">
            <h4 className="text-xs font-semibold uppercase tracking-wider text-base-content/60">
              {t("library.club_members", "Club Members")}
            </h4>

            {canManage && (
              <div className="flex flex-col sm:flex-row gap-2">
                <input
                  type="email"
                  aria-label={t(
                    "library.club_invite_email_placeholder",
                    "Invite member by email...",
                  )}
                  className="input input-bordered input-sm w-full sm:flex-1 min-w-0"
                  placeholder={t(
                    "library.club_invite_email_placeholder",
                    "Invite member by email...",
                  )}
                  value={inviteEmail}
                  onChange={(e) => setInviteEmail(e.target.value)}
                  onKeyDown={(e) => e.key === "Enter" && void handleInvite()}
                />
                <div className="flex gap-2 shrink-0">
                  <select
                    aria-label={t("library.club_invite_role", "Invite role")}
                    className="select select-bordered select-sm flex-1 sm:flex-initial"
                    value={inviteRole}
                    onChange={(e) =>
                      setInviteRole(e.target.value as "member" | "editor")
                    }
                  >
                    <option value="member">
                      {t("library.club_role_member", "Member")}
                    </option>
                    <option value="editor">
                      {t("library.club_role_editor", "Editor")}
                    </option>
                  </select>
                  <button
                    type="button"
                    className="btn btn-sm btn-primary gap-1 shrink-0"
                    onClick={() => void handleInvite()}
                    disabled={!inviteEmail.trim()}
                  >
                    <UserPlus className="w-3.5 h-3.5" />
                    {t("library.club_invite_btn", "Invite")}
                  </button>
                </div>
              </div>
            )}

            <div className="max-h-44 overflow-y-auto space-y-1.5 pr-1">
              {membersLoading ? (
                <div className="text-xs text-base-content/50 py-2">
                  {t("common.loading", "Loading...")}
                </div>
              ) : members.length === 0 ? (
                <div className="text-xs text-base-content/50 py-2">
                  {t(
                    "library.club_no_members",
                    "No invited members yet. Invite by email above.",
                  )}
                </div>
              ) : (
                members.map((m) => {
                  const isSelf = currentUser?.id === m.user_id;
                  return (
                    <div
                      key={m.user_id}
                      className="flex items-center justify-between gap-2 px-2.5 py-1.5 rounded-lg bg-base-200/50 text-xs"
                    >
                      <div className="min-w-0">
                        <div className="font-medium truncate">
                          {m.full_name || m.email}
                        </div>
                        {m.full_name && (
                          <div className="text-[11px] text-base-content/50 truncate">
                            {m.email}
                          </div>
                        )}
                      </div>
                      <div className="flex items-center gap-1.5 shrink-0">
                        {canManage ? (
                          <select
                            aria-label={`${m.full_name || m.email} ${t("admin.role", "Role")}`}
                            className="select select-bordered select-xs"
                            value={m.role}
                            onChange={(e) =>
                              void handleRoleChange(
                                m,
                                e.target.value as "member" | "editor" | "viewer",
                              )
                            }
                          >
                            <option value="member">
                              {t("library.club_role_member", "Member")}
                            </option>
                            <option value="editor">
                              {t("library.club_role_editor", "Editor")}
                            </option>
                            <option value="viewer">
                              {t("library.club_role_viewer", "Viewer")}
                            </option>
                          </select>
                        ) : (
                          <span className="badge badge-ghost badge-xs">
                            {m.role}
                          </span>
                        )}
                        {(canManage || isSelf) && (
                          <button
                            type="button"
                            className="btn btn-ghost btn-xs text-error"
                            onClick={() => void handleRemove(m.user_id)}
                            aria-label={
                              isSelf
                                ? t("library.club_leave", "Leave club")
                                : t("common.remove", "Remove")
                            }
                            title={
                              isSelf
                                ? t("library.club_leave", "Leave club")
                                : t("common.remove", "Remove")
                            }
                          >
                            <Trash2 className="w-3.5 h-3.5" aria-hidden="true" />
                          </button>
                        )}
                      </div>
                    </div>
                  );
                })
              )}
            </div>
          </div>
        )}

        <div className="modal-action pt-1">
          <button type="button" className="btn btn-ghost btn-sm" onClick={onClose}>
            {t("common.cancel", "Cancel")}
          </button>
          {canManage && (
            <button
              type="button"
              className="btn btn-primary btn-sm"
              disabled={!name.trim() || isSubmitting}
              onClick={() => void handleSave()}
            >
              {isSubmitting && (
                <span className="loading loading-spinner loading-xs" />
              )}
              {itemId ? t("common.save", "Save") : t("common.create", "Create")}
            </button>
          )}
        </div>
      </div>
      <div className="modal-backdrop bg-black/50" onClick={onClose} />
    </dialog>
  );
}
