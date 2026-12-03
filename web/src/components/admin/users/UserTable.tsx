import {
  KeyRound,
  LogOut,
  Mail,
  RotateCcw,
  Shield,
  Trash2,
  UserCog,
} from "lucide-react";
import React from "react";

import { getMediaUrl } from "@/config/api";
import type { User } from "@/types";
import { isAdminUser } from "@/utils/permission";

type UserTableProps = {
  users: User[];
  t: (key: string, fallback: string) => string;
  onEdit: (user: User) => void;
  onPassword: (user: User) => void;
  onRoles: (user: User) => void;
  onEmail: (user: User) => void;
  onRevokeSessions?: (user: User) => void;
  onDelete: (user: User) => void;
  onRestore: (user: User) => void;
  currentUserId?: string;
  isCallerOwner?: boolean;
  selectedUserIds?: string[];
  onToggleSelectAll?: () => void;
  onToggleSelectUser?: (id: string) => void;
  isAllSelected?: boolean;
};

export const UserTable: React.FC<UserTableProps> = ({
  users,
  t,
  onEdit,
  onPassword,
  onRoles,
  onEmail,
  onRevokeSessions,
  onDelete,
  onRestore,
  currentUserId,
  isCallerOwner = false,
  selectedUserIds = [],
  onToggleSelectAll,
  onToggleSelectUser,
  isAllSelected = false,
}) => (
  <div className="card overflow-hidden border border-base-200 bg-base-100 shadow-sm">
    <div className="overflow-x-auto">
      <table className="table min-w-full">
        <thead>
          <tr className="bg-base-200/50">
            {onToggleSelectAll && (
              <th className="w-10 px-3">
                <input
                  type="checkbox"
                  className="checkbox checkbox-primary checkbox-xs"
                  checked={isAllSelected}
                  onChange={onToggleSelectAll}
                  aria-label="Select all"
                />
              </th>
            )}
            <th className="text-xs font-semibold uppercase tracking-wider opacity-70 whitespace-nowrap">
              {t("admin.users", "User")}
            </th>
            <th className="text-xs font-semibold uppercase tracking-wider opacity-70 whitespace-nowrap">
              {t("admin.role", "Roles")}
            </th>
            <th className="text-xs font-semibold uppercase tracking-wider opacity-70 whitespace-nowrap">
              {t("admin.status", "Status")}
            </th>
            <th className="text-xs font-semibold uppercase tracking-wider opacity-70 whitespace-nowrap">
              {t("admin.joined", "Joined")}
            </th>
            <th className="text-right text-xs font-semibold uppercase tracking-wider opacity-70 whitespace-nowrap">
              {t("admin.actions", "Actions")}
            </th>
          </tr>
        </thead>
        <tbody>
          {users.length === 0 ? (
            <tr>
              <td colSpan={onToggleSelectAll ? 6 : 5} className="py-12 text-center opacity-50">
                {t(
                  "admin.no_users",
                  "No users found. Try adjusting your search.",
                )}
              </td>
            </tr>
          ) : (
            users.map((item) => {
              const isOwner = Boolean(item.is_owner);
              const isSelf = item.id === currentUserId;
              const isAdmin = isAdminUser(item);

              const canDelete =
                !isOwner && !isSelf && (!isAdmin || isCallerOwner);
              const canManage =
                isCallerOwner || isSelf || (!isAdmin && !isOwner);
              const isSelected = selectedUserIds.includes(item.id);

              return (
                <tr
                  key={item.id}
                  className={`hover ${item.is_deleted ? "bg-base-200 opacity-60" : ""} ${
                    isSelected ? "bg-primary/5" : ""
                  }`}
                >
                  {onToggleSelectUser && (
                    <td className="w-10 px-3">
                      <input
                        type="checkbox"
                        className="checkbox checkbox-primary checkbox-xs"
                        checked={isSelected}
                        onChange={() => onToggleSelectUser(item.id)}
                        aria-label={`Select ${item.full_name || item.email}`}
                      />
                    </td>
                  )}
                  <td>
                    <div className="flex items-center gap-3 min-w-40">
                      <div className="avatar">
                        <div className="flex h-8 w-8 items-center justify-center rounded-full bg-primary/10 text-primary overflow-hidden ring-1 ring-base-content/10">
                          {item.avatar_url ? (
                            <img
                              src={getMediaUrl(
                                item.avatar_url,
                                undefined,
                                item.updated_at,
                              )}
                              alt={item.full_name || item.email}
                              width={32}
                              height={32}
                              loading="lazy"
                              decoding="async"
                              className="w-full h-full object-cover"
                              onError={(e) => {
                                (e.target as HTMLElement).style.display =
                                  "none";
                              }}
                            />
                          ) : (
                            <span className="text-sm font-bold uppercase">
                              {item.full_name?.charAt(0) ||
                                item.email.charAt(0)}
                            </span>
                          )}
                        </div>
                      </div>
                      <div className="min-w-0">
                        <div className="font-bold truncate">
                          {item.full_name || t("admin.unnamed_user", "Unnamed")}
                        </div>
                        <div className="text-sm opacity-60 truncate">{item.email}</div>
                      </div>
                    </div>
                  </td>
                  <td>
                    <div className="flex flex-wrap gap-1 min-w-25">
                      {item.roles.map((role) => (
                        <span
                          key={role.id}
                          className="badge badge-primary badge-outline badge-sm font-semibold whitespace-nowrap"
                        >
                          {role.name}
                        </span>
                      ))}
                      {item.roles.length === 0 && (
                        <span className="text-sm opacity-50 whitespace-nowrap">
                          {t("admin.no_role", "No role")}
                        </span>
                      )}
                    </div>
                  </td>
                  <td className="whitespace-nowrap">
                    <span
                      className={`badge badge-sm font-medium whitespace-nowrap inline-flex items-center gap-1.5 ${
                        item.is_deleted
                          ? "badge-error badge-outline"
                          : "badge-success badge-outline"
                      }`}
                    >
                      <span
                        className={`h-1.5 w-1.5 rounded-full ${
                          item.is_deleted ? "bg-error" : "bg-success"
                        }`}
                      />
                      {item.is_deleted
                        ? t("admin.deleted", "Deleted")
                        : t("admin.active", "Active")}
                    </span>
                  </td>
                  <td className="text-sm opacity-70 whitespace-nowrap">
                    {item.created_at
                      ? new Date(item.created_at).toLocaleDateString()
                      : "-"}
                  </td>
                  <td className="text-right whitespace-nowrap">
                    <div className="join justify-end">
                      {!item.is_deleted ? (
                        <>
                          {canManage && (
                            <button
                              type="button"
                              onClick={() => onEdit(item)}
                              className="btn btn-ghost join-item btn-sm"
                              title={t("admin.action_edit_user", "Edit user")}
                              aria-label={`${t("admin.action_edit_user", "Edit user")}: ${item.full_name || item.email}`}
                            >
                              <UserCog className="h-4 w-4" aria-hidden="true" />
                            </button>
                          )}
                          {canManage && (
                            <button
                              type="button"
                              onClick={() => onPassword(item)}
                              className="btn btn-ghost join-item btn-sm text-warning hover:bg-warning/10"
                              title={t(
                                "admin.action_change_password",
                                "Change password",
                              )}
                              aria-label={`${t("admin.action_change_password", "Change password")}: ${item.full_name || item.email}`}
                            >
                              <KeyRound className="h-4 w-4" aria-hidden="true" />
                            </button>
                          )}
                          {canManage && (
                            <button
                              type="button"
                              onClick={() => onRoles(item)}
                              className="btn btn-ghost join-item btn-sm text-success hover:bg-success/10"
                              title={t(
                                "admin.action_manage_roles",
                                "Manage roles",
                              )}
                              aria-label={`${t("admin.action_manage_roles", "Manage roles")}: ${item.full_name || item.email}`}
                            >
                              <Shield className="h-4 w-4" aria-hidden="true" />
                            </button>
                          )}
                          {canManage && onRevokeSessions && (
                            <button
                              type="button"
                              onClick={() => onRevokeSessions(item)}
                              className="btn btn-ghost join-item btn-sm text-warning hover:bg-warning/10"
                              title={t(
                                "admin.action_revoke_sessions",
                                "Revoke all sessions",
                              )}
                              aria-label={`${t("admin.action_revoke_sessions", "Revoke all sessions")}: ${item.full_name || item.email}`}
                            >
                              <LogOut className="h-4 w-4" aria-hidden="true" />
                            </button>
                          )}
                          <button
                            type="button"
                            onClick={() => onEmail(item)}
                            className="btn btn-ghost join-item btn-sm text-info hover:bg-info/10"
                            title={t("admin.action_send_email", "Send email")}
                            aria-label={`${t("admin.action_send_email", "Send email")}: ${item.full_name || item.email}`}
                          >
                            <Mail className="h-4 w-4" aria-hidden="true" />
                          </button>
                          {canDelete && (
                            <button
                              type="button"
                              onClick={() => onDelete(item)}
                              className="btn btn-ghost join-item btn-sm text-error hover:bg-error/10"
                              title={t(
                                "admin.action_delete_user",
                                "Delete user",
                              )}
                              aria-label={`${t("admin.action_delete_user", "Delete user")}: ${item.full_name || item.email}`}
                            >
                              <Trash2 className="h-4 w-4" aria-hidden="true" />
                            </button>
                          )}
                        </>
                      ) : (
                        <>
                          {isCallerOwner && (
                            <button
                              type="button"
                              onClick={() => onRestore(item)}
                              className="btn btn-ghost join-item btn-sm text-success hover:bg-success/10"
                              title={t(
                                "admin.action_restore_user",
                                "Restore user",
                              )}
                              aria-label={`${t("admin.action_restore_user", "Restore user")}: ${item.full_name || item.email}`}
                            >
                              <RotateCcw className="h-4 w-4" aria-hidden="true" />
                            </button>
                          )}
                        </>
                      )}
                    </div>
                  </td>
                </tr>
              );
            })
          )}
        </tbody>
      </table>
    </div>
  </div>
);
