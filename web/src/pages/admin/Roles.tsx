import {
  useAssignRolePermissionsMutation,
  useCreateRoleMutation,
  useDeleteRoleMutation,
  useLibrariesQuery,
  usePermissionsQuery,
  useReorderRolesMutation,
  useRolesQuery,
  useUpdateRoleMutation,
} from "@/hooks";
import { LibraryScopeSelector } from "@/components/admin";
import type { CreateRoleRequest } from "@/types";
import {
  AlertCircle,
  BookOpen,
  ChevronDown,
  ChevronUp,
  ChevronsDown,
  ChevronsUp,
  FolderArchive,
  GripVertical,
  Library,
  Loader2,
  MessageSquare,
  Pencil,
  Plus,
  RefreshCw,
  Save,
  Search,
  Settings,
  Shield,
  ShieldAlert,
  Trash2,
  X,
} from "lucide-react";
import { SyntheticEvent, useEffect, useMemo, useState } from "react";
import { toast } from "react-toastify";

interface PermissionAssignment {
  permission_key: string;
  effect: "allow" | "deny";
  conditions: Record<string, unknown>;
}

const PERM_CATEGORIES = [
  {
    id: "reading",
    name: "Book Reading & Discovery",
    titleKey: "admin.perm_cat_reading",
    icon: BookOpen,
    keys: [
      "book.read",
      "book.tts",
      "book.search.deep",
      "book.download",
      "book.offline",
      "book.send_email",
      "book.share",
    ],
  },
  {
    id: "interactions",
    name: "Interactions & Personal Features",
    titleKey: "admin.perm_cat_interactions",
    icon: MessageSquare,
    keys: [
      "book.bookmark",
      "book.collection",
      "book.highlight",
      "book.review.create",
      "book.review.delete",
      "book_request.create",
      "book_request.manage",
      "user.stats.read",
      "tracker.sync",
      "user.font.manage",
      "user.soundscape.manage",
      "user.theme.manage",
    ],
  },
  {
    id: "content",
    name: "Book Content Management",
    titleKey: "admin.perm_cat_content",
    icon: FolderArchive,
    keys: [
      "book.upload",
      "book.edit",
      "book.metadata.fetch",
      "book.repair",
      "book.delete",
      "book.duplicate.manage",
      "book.archive",
      "book.bulk.manage",
    ],
  },
  {
    id: "library",
    name: "Library Management",
    titleKey: "admin.perm_cat_library",
    icon: Library,
    keys: ["library.read", "library.manage"],
  },
  {
    id: "integration",
    name: "External Sync & Integration",
    titleKey: "admin.perm_cat_integration",
    icon: RefreshCw,
    keys: [
      "opds.read",
      "opds.download",
      "webdav.read",
      "webdav.download",
      "kobo.sync",
      "komga.sync",
      "calibre.sync",
      "podcast.manage",
    ],
  },
  {
    id: "admin",
    name: "System Administration",
    titleKey: "admin.perm_cat_admin",
    icon: Settings,
    keys: [
      "admin.access",
      "user.manage",
      "role.manage",
      "setting.manage",
      "job.read",
      "job.manage",
      "system.log.read",
      "system.backup",
      "webhook.manage",
      "admin.soundscape.manage",
      "admin.font.manage",
      "admin.theme.manage",
    ],
  },
];

import { useRoleAdminStore } from "@/stores";
import { useDocumentTitle } from "@/hooks/useDocumentTitle";
import { Trans, useTranslation } from "react-i18next";
import { useQueryClient } from "@tanstack/react-query";
import { useShallow } from "zustand/react/shallow";

export function Roles() {
  const { t } = useTranslation();
  useDocumentTitle(t("admin.roles", "Roles & Permissions"));
  const queryClient = useQueryClient();
  const {
    data: roles = [],
    isFetching: rolesFetching,
    refetch: refetchRoles,
  } = useRolesQuery();
  const {
    data: permissions = [],
    isFetching: permissionsFetching,
    refetch: refetchPermissions,
  } = usePermissionsQuery();
  const { data: libraries = [] } = useLibrariesQuery();

  const createRoleMutation = useCreateRoleMutation();
  const updateRoleMutation = useUpdateRoleMutation();
  const deleteRoleMutation = useDeleteRoleMutation();
  const assignPermissionsMutation = useAssignRolePermissionsMutation();
  const reorderRolesMutation = useReorderRolesMutation();

  const reorderRoles = (ids: string[]) =>
    reorderRolesMutation.mutate(ids, {
      onError: (err) =>
        toast.error(err instanceof Error ? err.message : String(err)),
    });

  const handleMoveUp = (index: number, e: SyntheticEvent) => {
    e.stopPropagation();
    if (index <= 0) return;
    const newRoles = [...roles];
    const temp = newRoles[index - 1];
    newRoles[index - 1] = newRoles[index];
    newRoles[index] = temp;
    reorderRoles(newRoles.map((r) => r.id));
  };

  const handleMoveDown = (index: number, e: SyntheticEvent) => {
    e.stopPropagation();
    if (index >= roles.length - 1) return;
    const newRoles = [...roles];
    const temp = newRoles[index + 1];
    newRoles[index + 1] = newRoles[index];
    newRoles[index] = temp;
    reorderRoles(newRoles.map((r) => r.id));
  };

  const [draggedIndex, setDraggedIndex] = useState<number | null>(null);

  const handleDragStart = (index: number) => {
    setDraggedIndex(index);
  };

  const handleDragOver = (e: React.DragEvent) => {
    e.preventDefault();
  };

  const handleDrop = (dropIndex: number) => {
    if (draggedIndex === null || draggedIndex === dropIndex) return;
    const newRoles = [...roles];
    const [moved] = newRoles.splice(draggedIndex, 1);
    newRoles.splice(dropIndex, 0, moved);
    setDraggedIndex(null);
    reorderRoles(newRoles.map((r) => r.id));
  };

  const {
    selectedRole,
    setSelectedRole,
    assignments,
    setAssignments,
    showModal,
    setShowModal,
    modalMode,
    setModalMode,
    form,
    setForm,
    roleToDelete,
    setRoleToDelete,
  } = useRoleAdminStore(
    useShallow((state) => ({
      selectedRole: state.selectedRole,
      setSelectedRole: state.setSelectedRole,
      assignments: state.assignments,
      setAssignments: state.setAssignments,
      showModal: state.showModal,
      setShowModal: state.setShowModal,
      modalMode: state.modalMode,
      setModalMode: state.setModalMode,
      form: state.form,
      setForm: state.setForm,
      roleToDelete: state.roleToDelete,
      setRoleToDelete: state.setRoleToDelete,
    })),
  );

  const saving =
    createRoleMutation.isPending ||
    updateRoleMutation.isPending ||
    deleteRoleMutation.isPending ||
    assignPermissionsMutation.isPending;

  const getPermissionDescription = (perm: {
    key: string;
    description?: string;
  }) => {
    const key = `admin.perm_${perm.key.replace(/\./g, "_")}`;
    const translated = t(key);
    const raw =
      translated && translated !== key
        ? translated
        : perm.description || perm.key;
    return raw.replace(/[\p{Emoji}\u200d\ufe0f]/gu, "").trim();
  };

  const [permSearch, setPermSearch] = useState("");
  const [expandedCategories, setExpandedCategories] = useState<
    Record<string, boolean>
  >({});

  const toggleCategory = (id: string) => {
    setExpandedCategories((prev) => ({
      ...prev,
      [id]: !prev[id],
    }));
  };

  const allExpanded =
    PERM_CATEGORIES.length > 0 &&
    PERM_CATEGORIES.every((cat) => !!expandedCategories[cat.id]);

  const toggleAllCategories = () => {
    const nextState = !allExpanded;
    const newMap: Record<string, boolean> = {};
    PERM_CATEGORIES.forEach((cat) => {
      newMap[cat.id] = nextState;
    });
    setExpandedCategories(newMap);
  };

  useEffect(() => {
    if (roles.length > 0) {
      if (!selectedRole || !roles.some((r) => r.id === selectedRole.id)) {
        setSelectedRole(roles[0]);
      } else {
        const updated = roles.find((r) => r.id === selectedRole.id);
        if (updated) setSelectedRole(updated);
      }
    }
  }, [roles]);

  useEffect(() => {
    if (selectedRole?.permissions) {
      setAssignments(
        selectedRole.permissions.map((rp) => ({
          permission_key: rp.permission_key,
          effect: rp.effect || "allow",
          conditions: rp.conditions || {},
        })),
      );
    } else {
      setAssignments([]);
    }
  }, [selectedRole?.id]);

  function isAssigned(key: string): boolean {
    return assignments.some((a) => a.permission_key === key);
  }

  function getAssignment(key: string): PermissionAssignment | undefined {
    return assignments.find((a) => a.permission_key === key);
  }

  function togglePermission(key: string) {
    setAssignments((prev) => {
      if (prev.some((a) => a.permission_key === key)) {
        return prev.filter((a) => a.permission_key !== key);
      }
      return [
        ...prev,
        { permission_key: key, effect: "allow", conditions: {} },
      ];
    });
  }

  function setEffect(key: string, effect: "allow" | "deny") {
    setAssignments((prev) =>
      prev.map((a) => (a.permission_key === key ? { ...a, effect } : a)),
    );
  }

  function savePermissions() {
    if (!selectedRole) return;
    if (selectedRole.is_admin) {
      toast.warning(t("admin.role_no_modify_admin"));
      return;
    }
    assignPermissionsMutation.mutate(
      {
        roleID: selectedRole.id,
        assignments: assignments.map((a) => ({
          permission_key: a.permission_key,
          effect: a.effect,
          conditions: a.conditions,
        })),
      },
      {
        onSuccess: () => toast.success(t("admin.permissions_updated")),
        onError: (err) =>
          toast.error(err instanceof Error ? err.message : String(err)),
      },
    );
  }

  function openCreate() {
    setForm({ name: "", description: "", auto_assign: false });
    setModalMode("create");
    setShowModal(true);
  }

  function openEdit() {
    if (!selectedRole) return;
    if (selectedRole.is_admin) {
      toast.warning(t("admin.role_no_edit_admin"));
      return;
    }
    setForm({
      name: selectedRole.name,
      description: selectedRole.description || "",
      auto_assign: selectedRole.auto_assign || false,
    });
    setModalMode("edit");
    setShowModal(true);
  }

  function handleSave(e: SyntheticEvent) {
    e.preventDefault();
    if (modalMode === "create") {
      const data: CreateRoleRequest = {
        name: form.name,
        description: form.description,
        auto_assign: form.auto_assign,
      };
      createRoleMutation.mutate(data, {
        onSuccess: () => {
          toast.success(t("admin.role_created", "Role created"));
          setShowModal(false);
        },
        onError: (err) =>
          toast.error(err instanceof Error ? err.message : String(err)),
      });
    } else if (selectedRole) {
      updateRoleMutation.mutate(
        {
          id: selectedRole.id,
          data: {
            name: form.name,
            description: form.description,
            auto_assign: form.auto_assign,
          },
        },
        {
          onSuccess: () => {
            toast.success(t("admin.role_updated", "Role updated"));
            setShowModal(false);
          },
          onError: (err) =>
            toast.error(err instanceof Error ? err.message : String(err)),
        },
      );
    }
  }

  function confirmDelete() {
    if (!roleToDelete) return;
    deleteRoleMutation.mutate(roleToDelete.id, {
      onSuccess: () => {
        toast.success(t("admin.role_deleted", "Role deleted"));
        setRoleToDelete(null);
      },
      onError: (err) =>
        toast.error(err instanceof Error ? err.message : String(err)),
    });
  }

  const hasChanges = useMemo(() => {
    if (!selectedRole || !selectedRole.permissions) return false;
    const orig = selectedRole.permissions;
    if (orig.length !== assignments.length) return true;
    return assignments.some((a) => {
      const found = orig.find((o) => o.permission_key === a.permission_key);
      if (!found) return true;
      if ((found.effect || "allow") !== a.effect) return true;
      const origLibIds = ((found.conditions?.library_ids as string[]) || [])
        .slice()
        .sort()
        .join(",");
      const currLibIds = ((a.conditions?.library_ids as string[]) || [])
        .slice()
        .sort()
        .join(",");
      return origLibIds !== currLibIds;
    });
  }, [selectedRole, assignments]);

  const canModify =
    selectedRole && !selectedRole.is_admin && !selectedRole.is_banned;

  return (
    <div className="flex flex-col h-full bg-base-100">
      <header className="px-4 py-4 sm:px-6 lg:px-8 lg:py-6 border-b border-base-200 flex items-center justify-between gap-3 sm:gap-4 bg-base-100/50 backdrop-blur-xl sticky top-0 z-10">
        <div className="min-w-0 flex-1">
          <h1 className="text-xl sm:text-2xl font-bold tracking-tight">
            {t("admin.role_management", "Role Management")}
          </h1>
          <p className="text-xs sm:text-sm text-base-content/60 mt-0.5 sm:mt-1 line-clamp-1 sm:line-clamp-none">
            {t(
              "admin.role_management_desc",
              "Create, edit roles and manage permissions",
            )}
          </p>
        </div>
        <button
          type="button"
          onClick={async () => {
            await queryClient.invalidateQueries({
              queryKey: ["admin", "roles"],
            });
            await queryClient.invalidateQueries({
              queryKey: ["admin", "permissions"],
            });
            await Promise.all([refetchRoles(), refetchPermissions()]);
            toast.info(t("common.refreshed", "Data refreshed"));
          }}
          className="btn btn-square btn-ghost btn-sm sm:btn-md shrink-0"
          title={t("admin.operations.refresh", "Refresh")}
          aria-label={t("admin.operations.refresh", "Refresh")}
          disabled={rolesFetching || permissionsFetching}
        >
          <RefreshCw
            className={`h-4 w-4 sm:h-5 sm:w-5 ${rolesFetching || permissionsFetching ? "animate-spin" : ""}`}
          />
        </button>
      </header>

      {/* Main Content */}
      <div className="flex-1 overflow-auto p-4 sm:p-6 lg:p-8">
        <div className="flex flex-col lg:flex-row gap-6 max-w-7xl mx-auto h-full items-start">
          {/* Roles Sidebar */}
          <div className="w-full lg:w-95 xl:w-100 shrink-0 flex flex-col gap-4">
            <div className="flex items-center justify-between">
              <h2 className="text-lg font-bold">
                {t("admin.roles", "Roles")} ({roles.length})
              </h2>
              <button
                onClick={openCreate}
                className="btn btn-primary btn-sm gap-1.5"
              >
                <Plus className="h-4 w-4" /> {t("admin.add_role", "Add Role")}
              </button>
            </div>

            <div className="space-y-2">
              {roles.map((r, index) => {
                const isSelected = selectedRole?.id === r.id;
                return (
                  <div
                    key={r.id}
                    draggable
                    onDragStart={() => handleDragStart(index)}
                    onDragOver={handleDragOver}
                    onDrop={() => handleDrop(index)}
                    onClick={() => setSelectedRole(r)}
                    className={`p-4 rounded-xl border transition-all cursor-pointer flex items-center justify-between ${
                      isSelected
                        ? "bg-primary/10 border-primary shadow-sm"
                        : "bg-base-100 border-base-200 hover:border-base-300"
                    }`}
                  >
                    <div className="min-w-0 flex-1 flex items-start gap-2.5">
                      <GripVertical className="h-4 w-4 shrink-0 text-base-content/30 cursor-grab active:cursor-grabbing mt-0.5" />
                      <div className="min-w-0 flex-1">
                        <div className="flex items-center gap-1.5 flex-wrap">
                          <Shield
                            className={`h-4 w-4 shrink-0 ${isSelected ? "text-primary" : "text-base-content/40"}`}
                          />
                          <span className="font-bold text-sm text-base-content shrink-0">
                            {r.name}
                          </span>
                          <span className="badge badge-ghost badge-xs font-mono shrink-0 whitespace-nowrap">
                            {t("admin.role_rank", "Rank #{{n}}", {
                              n: index + 1,
                            })}
                          </span>
                          {r.is_admin && (
                            <span className="badge badge-error badge-xs shrink-0 whitespace-nowrap">
                              {t("admin.role_badge_admin", "Admin")}
                            </span>
                          )}
                          {r.is_system && !r.is_admin && (
                            <span className="badge badge-neutral badge-xs shrink-0 whitespace-nowrap">
                              {t("admin.role_badge_system", "System")}
                            </span>
                          )}
                          {r.auto_assign && (
                            <span className="badge badge-info badge-xs shrink-0 whitespace-nowrap">
                              {t("admin.role_badge_auto", "Auto")}
                            </span>
                          )}
                        </div>
                        {r.description && (
                          <p className="text-xs text-base-content/60 truncate mt-1 pl-6">
                            {r.description}
                          </p>
                        )}
                      </div>
                    </div>

                    <div className="flex items-center gap-1 shrink-0 ml-2">
                      <button
                        type="button"
                        disabled={index === 0 || reorderRolesMutation.isPending}
                        onClick={(e) => handleMoveUp(index, e)}
                        className="btn btn-ghost btn-xs btn-square"
                        title={t("admin.role_move_up", "Move Up Priority")}
                        aria-label={`${t("admin.role_move_up", "Move Up Priority")}: ${r.name}`}
                      >
                        <ChevronUp className="h-3.5 w-3.5" />
                      </button>
                      <button
                        type="button"
                        disabled={
                          index === roles.length - 1 ||
                          reorderRolesMutation.isPending
                        }
                        onClick={(e) => handleMoveDown(index, e)}
                        className="btn btn-ghost btn-xs btn-square"
                        title={t("admin.role_move_down", "Move Down Priority")}
                        aria-label={`${t("admin.role_move_down", "Move Down Priority")}: ${r.name}`}
                      >
                        <ChevronDown className="h-3.5 w-3.5" />
                      </button>
                      {!r.is_admin && !r.is_system && (
                        <button
                          type="button"
                          onClick={(e) => {
                            e.stopPropagation();
                            setRoleToDelete(r);
                          }}
                          className="btn btn-ghost btn-xs text-error btn-square"
                          title={t("admin.role_delete", "Delete role")}
                          aria-label={`${t("admin.role_delete", "Delete role")}: ${r.name}`}
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                        </button>
                      )}
                    </div>
                  </div>
                );
              })}
            </div>
          </div>

          {/* Permissions Matrix */}
          <div className="flex-1 min-w-0 w-full flex flex-col gap-4">
            {selectedRole ? (
              <>
                <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4 bg-base-200/50 p-4 rounded-xl border border-base-200">
                  <div>
                    <div className="flex items-center gap-2">
                      <h2 className="text-xl font-bold">{selectedRole.name}</h2>
                      {selectedRole.is_admin && (
                        <span className="badge badge-error">
                          {t("admin.role_full_access", "Full Admin Access")}
                        </span>
                      )}
                      {selectedRole.is_banned && (
                        <span className="badge badge-warning text-warning-content font-bold">
                          {t("admin.role_blocked", "Blocked Account")}
                        </span>
                      )}
                    </div>
                    <p className="text-xs text-base-content/60 mt-1">
                      {selectedRole.description ||
                        t(
                          "admin.role_no_description",
                          "No description provided.",
                        )}
                    </p>
                  </div>

                  <div className="flex items-center gap-2 self-start sm:self-center">
                    {canModify && (
                      <button
                        onClick={openEdit}
                        className="btn btn-outline btn-sm gap-1.5"
                      >
                        <Pencil className="h-3.5 w-3.5" />{" "}
                        {t("admin.role_edit", "Edit Role")}
                      </button>
                    )}
                    {!selectedRole.is_admin && !selectedRole.is_banned && (
                      <button
                        onClick={savePermissions}
                        disabled={saving}
                        className="btn btn-primary btn-sm gap-1.5"
                      >
                        {saving ? (
                          <Loader2 className="h-4 w-4 animate-spin" />
                        ) : (
                          <Save className="h-4 w-4" />
                        )}
                        {t("admin.role_save_permissions", "Save Permissions")}
                      </button>
                    )}
                  </div>
                </div>

                {selectedRole.is_admin ? (
                  <div className="bg-base-200/30 border border-base-200 rounded-xl p-8 text-center flex flex-col items-center gap-2">
                    <Shield className="h-12 w-12 text-error opacity-80" />
                    <h3 className="font-bold text-lg">
                      {t("admin.role_admin_title", "Administrator Role")}
                    </h3>
                    <p className="text-xs text-base-content/60 max-w-md">
                      {t(
                        "admin.role_admin_desc",
                        "Users with the ADMIN role automatically bypass all permission checks and have full unrestricted system access.",
                      )}
                    </p>
                  </div>
                ) : selectedRole.is_banned ? (
                  <div className="bg-base-200/30 border border-base-200 rounded-xl p-8 text-center flex flex-col items-center gap-2">
                    <Shield className="h-12 w-12 text-warning opacity-80" />
                    <h3 className="font-bold text-lg">
                      {t("admin.role_banned_title", "Banned / Blocked Role")}
                    </h3>
                    <p className="text-xs text-base-content/60 max-w-md">
                      {t(
                        "admin.role_banned_desc",
                        "Users with the BANNED role are blocked immediately. They are denied all actions and system permissions.",
                      )}
                    </p>
                  </div>
                ) : (
                  <div className="bg-base-100 border border-base-200 rounded-xl overflow-hidden shadow-sm">
                    {/* Header + Search Bar + Expand/Collapse All */}
                    <div className="p-3 sm:p-4 border-b border-base-200 bg-base-200/30 flex flex-col sm:flex-row sm:items-center justify-between gap-3">
                      <div className="flex items-center gap-2.5">
                        <span className="font-bold text-sm">
                          {t(
                            "admin.role_permissions_count",
                            "Permissions ({{n}})",
                            { n: permissions.length },
                          )}
                        </span>
                        <span className="badge badge-sm badge-neutral font-mono">
                          {t("admin.role_assigned_count", "{{n}} assigned", {
                            n: assignments.length,
                          })}
                        </span>
                      </div>

                      <div className="flex items-center gap-2">
                        {/* Discord-style Search Input */}
                        <div className="relative flex-1 sm:w-60">
                          <Search className="w-3.5 h-3.5 text-base-content/40 absolute left-2.5 top-1/2 -translate-y-1/2 z-10 pointer-events-none" />
                          <input
                            type="text"
                            value={permSearch}
                            onChange={(e) => setPermSearch(e.target.value)}
                            placeholder={t(
                              "admin.search_permissions",
                              "Search permissions...",
                            )}
                            className="input input-xs sm:input-sm input-bordered w-full pl-8 pr-7"
                          />
                          {permSearch && (
                            <button
                              type="button"
                              onClick={() => setPermSearch("")}
                              className="absolute right-2 top-1/2 -translate-y-1/2 text-base-content/40 hover:text-base-content"
                            >
                              <X className="w-3.5 h-3.5" />
                            </button>
                          )}
                        </div>

                        {/* Expand / Collapse All Button */}
                        <button
                          type="button"
                          onClick={toggleAllCategories}
                          className="btn btn-ghost btn-xs sm:btn-sm gap-1 text-xs font-medium shrink-0"
                          title={
                            allExpanded
                              ? t("admin.collapse_all", "Collapse All")
                              : t("admin.expand_all", "Expand All")
                          }
                        >
                          {allExpanded ? (
                            <>
                              <ChevronsUp className="w-3.5 h-3.5" />
                              <span className="hidden sm:inline">
                                {t("admin.collapse_all", "Collapse All")}
                              </span>
                            </>
                          ) : (
                            <>
                              <ChevronsDown className="w-3.5 h-3.5" />
                              <span className="hidden sm:inline">
                                {t("admin.expand_all", "Expand All")}
                              </span>
                            </>
                          )}
                        </button>
                      </div>
                    </div>

                    <div className="divide-y divide-base-200">
                      {(() => {
                        const query = permSearch.trim().toLowerCase();
                        const allCategoryKeys = PERM_CATEGORIES.flatMap(
                          (cat) => cat.keys,
                        );

                        let totalMatches = 0;

                        const renderedCategories = PERM_CATEGORIES.map(
                          (category) => {
                            let categoryPerms = permissions.filter((p) =>
                              category.keys.includes(p.key),
                            );
                            const otherPerms = permissions.filter(
                              (p) => !allCategoryKeys.includes(p.key),
                            );
                            if (
                              category.id === "admin" &&
                              otherPerms.length > 0
                            ) {
                              categoryPerms = [
                                ...categoryPerms,
                                ...otherPerms,
                              ];
                            }
                            if (categoryPerms.length === 0) return null;

                            const totalCategoryPerms = categoryPerms.length;
                            const assignedCount = categoryPerms.filter((p) =>
                              isAssigned(p.key),
                            ).length;

                            if (query) {
                              categoryPerms = categoryPerms.filter((p) => {
                                const desc = getPermissionDescription(
                                  p,
                                ).toLowerCase();
                                const k = p.key.toLowerCase();
                                return (
                                  desc.includes(query) || k.includes(query)
                                );
                              });
                              if (categoryPerms.length === 0) return null;
                            }

                            totalMatches += categoryPerms.length;
                            const isExpanded = query
                              ? true
                              : !!expandedCategories[category.id];

                            return (
                              <div
                                key={category.id}
                                className="border-b border-base-200 last:border-b-0"
                              >
                                <button
                                  type="button"
                                  onClick={() => toggleCategory(category.id)}
                                  className="w-full bg-base-200/30 hover:bg-base-200/60 px-4 py-3 flex items-center justify-between text-left transition-colors select-none group cursor-pointer"
                                >
                                  <div className="flex items-center gap-2.5 min-w-0">
                                    <ChevronDown
                                      className={`w-4 h-4 text-base-content/50 group-hover:text-base-content transition-transform duration-200 shrink-0 ${
                                        isExpanded ? "rotate-0" : "-rotate-90"
                                      }`}
                                    />
                                    <category.icon className="w-4 h-4 text-primary shrink-0" />
                                    <span className="font-semibold text-xs tracking-wide uppercase text-base-content/80 group-hover:text-base-content truncate">
                                      {t(category.titleKey, category.name)
                                        .replace(/[\p{Emoji}\u200d\ufe0f]/gu, "")
                                        .trim()}
                                    </span>
                                  </div>
                                  <div className="flex items-center gap-2 shrink-0 ml-2">
                                    <span
                                      className={`badge badge-sm font-mono ${
                                        assignedCount > 0
                                          ? "badge-primary font-semibold"
                                          : "badge-ghost opacity-70"
                                      }`}
                                    >
                                      {assignedCount}/{totalCategoryPerms}
                                    </span>
                                  </div>
                                </button>

                                {isExpanded && (
                                  <div className="divide-y divide-base-200/60 bg-base-100/50">
                                    {categoryPerms.map((perm) => {
                                      const assigned = isAssigned(perm.key);
                                      const assignment = getAssignment(
                                        perm.key,
                                      );

                                      return (
                                        <div
                                          key={perm.key}
                                          className="p-3.5 sm:p-4 flex flex-col gap-2.5 sm:gap-3 hover:bg-base-200/20 transition-colors"
                                        >
                                          <div className="flex items-start justify-between gap-3 sm:gap-4">
                                            <label className="flex items-start gap-3 flex-1 min-w-0 cursor-pointer select-none">
                                              <input
                                                type="checkbox"
                                                checked={assigned}
                                                onChange={() =>
                                                  togglePermission(perm.key)
                                                }
                                                className="checkbox checkbox-primary checkbox-sm mt-0.5 shrink-0"
                                              />
                                              <div className="min-w-0 flex-1">
                                                <div className="flex items-baseline gap-2 flex-wrap">
                                                  <span
                                                    className={`text-sm leading-snug wrap-break-word ${
                                                      assigned
                                                        ? "font-bold text-base-content"
                                                        : "font-medium text-base-content/80"
                                                    }`}
                                                  >
                                                    {getPermissionDescription(
                                                      perm,
                                                    )}
                                                  </span>
                                                  <span className="font-mono text-[10px] bg-base-200 text-base-content/60 px-1.5 py-0.5 rounded shrink-0">
                                                    {perm.key}
                                                  </span>
                                                </div>
                                              </div>
                                            </label>

                                            {/* Desktop Only: Effect Toggle */}
                                            {assigned && (
                                              <div className="hidden sm:flex items-center gap-1 bg-base-200 p-1 rounded-lg shrink-0">
                                                <button
                                                  type="button"
                                                  onClick={() =>
                                                    setEffect(
                                                      perm.key,
                                                      "allow",
                                                    )
                                                  }
                                                  className={`btn btn-xs ${
                                                    assignment?.effect ===
                                                    "allow"
                                                      ? "btn-success font-bold"
                                                      : "btn-ghost text-base-content/60"
                                                  }`}
                                                >
                                                  {t(
                                                    "admin.role_effect_allow",
                                                    "Allow",
                                                  )}
                                                </button>
                                                <button
                                                  type="button"
                                                  onClick={() =>
                                                    setEffect(
                                                      perm.key,
                                                      "deny",
                                                    )
                                                  }
                                                  className={`btn btn-xs ${
                                                    assignment?.effect ===
                                                    "deny"
                                                      ? "btn-error font-bold"
                                                      : "btn-ghost text-base-content/60"
                                                  }`}
                                                >
                                                  {t(
                                                    "admin.role_effect_deny",
                                                    "Deny",
                                                  )}
                                                </button>
                                              </div>
                                            )}
                                          </div>

                                          {/* Active Permission Settings (Mobile Effect Toggle + Library Scope) */}
                                          {assigned && (
                                            <div className="sm:pl-7 pl-1.5 flex flex-col gap-2 pt-0.5">
                                              {/* Mobile Only: Effect Toggle */}
                                              <div className="sm:hidden flex items-center justify-between gap-2 py-0.5">
                                                <span className="text-xs font-semibold text-base-content/70 flex items-center gap-1.5">
                                                  <ShieldAlert className="w-3.5 h-3.5 opacity-70" />
                                                  {t(
                                                    "admin.role_effect_label",
                                                    "Effect",
                                                  )}
                                                  :
                                                </span>
                                                <div className="flex items-center gap-1 bg-base-200/90 p-0.5 rounded-lg border border-base-300/40 shrink-0">
                                                  <button
                                                    type="button"
                                                    onClick={() =>
                                                      setEffect(
                                                        perm.key,
                                                        "allow",
                                                      )
                                                    }
                                                    className={`px-3 py-1 text-xs rounded-md font-medium transition-all ${
                                                      assignment?.effect ===
                                                      "allow"
                                                        ? "bg-success text-success-content font-bold shadow-xs"
                                                        : "text-base-content/60 hover:text-base-content"
                                                    }`}
                                                  >
                                                    {t(
                                                      "admin.role_effect_allow",
                                                      "Allow",
                                                    )}
                                                  </button>
                                                  <button
                                                    type="button"
                                                    onClick={() =>
                                                      setEffect(
                                                        perm.key,
                                                        "deny",
                                                      )
                                                    }
                                                    className={`px-3 py-1 text-xs rounded-md font-medium transition-all ${
                                                      assignment?.effect ===
                                                      "deny"
                                                        ? "bg-error text-error-content font-bold shadow-xs"
                                                        : "text-base-content/60 hover:text-base-content"
                                                    }`}
                                                  >
                                                    {t(
                                                      "admin.role_effect_deny",
                                                      "Deny",
                                                    )}
                                                  </button>
                                                </div>
                                              </div>

                                              {/* Library Scope Selector (Only for non-admin categories) */}
                                              {category.id !== "admin" && (
                                                <LibraryScopeSelector
                                                  selectedLibraryIds={
                                                    (assignment?.conditions
                                                      ?.library_ids as string[]) ||
                                                    []
                                                  }
                                                  onChange={(ids) => {
                                                    setAssignments((prev) =>
                                                      prev.map((a) =>
                                                        a.permission_key ===
                                                        perm.key
                                                          ? {
                                                              ...a,
                                                              conditions:
                                                                ids.length > 0
                                                                  ? {
                                                                      library_ids:
                                                                        ids,
                                                                    }
                                                                  : {},
                                                            }
                                                          : a,
                                                      ),
                                                    );
                                                  }}
                                                  libraries={libraries}
                                                />
                                              )}
                                            </div>
                                          )}
                                        </div>
                                      );
                                    })}
                                  </div>
                                )}
                              </div>
                            );
                          },
                        );

                        if (query && totalMatches === 0) {
                          return (
                            <div className="p-8 text-center text-sm text-base-content/60 flex flex-col items-center gap-2">
                              <Search className="w-8 h-8 opacity-40" />
                              <p>
                                {t(
                                  "admin.no_perms_found",
                                  "No permissions match your search",
                                )}
                              </p>
                            </div>
                          );
                        }

                        return renderedCategories;
                      })()}
                    </div>
                  </div>
                )}
              </>
            ) : (
              <div className="bg-base-200/30 border border-base-200 rounded-xl p-12 text-center flex flex-col items-center gap-2">
                <Shield className="h-10 w-10 text-base-content/30" />
                <p className="text-sm font-medium text-base-content/60">
                  {t(
                    "admin.role_select_prompt",
                    "Select a role from the sidebar to edit permissions.",
                  )}
                </p>
              </div>
            )}
          </div>
        </div>
      </div>

      {/* Floating Save Action Bar on Mobile */}
      {hasChanges && canModify && (
        <div className="fixed sm:hidden bottom-4 left-4 right-4 z-40 bg-base-100/95 backdrop-blur-md border border-primary/30 shadow-2xl rounded-2xl p-3 flex items-center justify-between gap-3 animate-in slide-in-from-bottom duration-200">
          <div className="flex items-center gap-2 min-w-0">
            <span className="relative flex h-2.5 w-2.5 shrink-0">
              <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-primary opacity-75"></span>
              <span className="relative inline-flex rounded-full h-2.5 w-2.5 bg-primary"></span>
            </span>
            <span className="text-xs font-semibold truncate text-base-content">
              {t("admin.unsaved_changes", "Unsaved changes")}
            </span>
          </div>
          <button
            onClick={savePermissions}
            disabled={saving}
            className="btn btn-primary btn-sm shadow-md gap-1.5 shrink-0"
          >
            {saving ? (
              <Loader2 className="h-4 w-4 animate-spin" />
            ) : (
              <Save className="h-4 w-4" />
            )}
            {t("admin.role_save_permissions", "Save Permissions")}
          </button>
        </div>
      )}

      {/* Role Create/Edit Modal */}
      {showModal && (
        <dialog className="modal modal-open">
          <div className="modal-box max-w-md max-h-[80dvh] sm:max-h-[85vh] p-0 overflow-hidden flex flex-col">
            <div className="px-4 sm:px-6 py-3.5 sm:py-4 border-b border-base-200 flex items-center justify-between gap-3 shrink-0 bg-base-100">
              <h3 className="font-bold text-lg leading-tight">
                {modalMode === "create"
                  ? t("admin.role_create_title", "Create New Role")
                  : t("admin.role_edit", "Edit Role")}
              </h3>
              <button
                type="button"
                onClick={() => setShowModal(false)}
                className="btn btn-ghost btn-circle btn-sm -mr-1.5 text-base-content/70 hover:text-base-content shrink-0"
                aria-label={t("common.close", "Close")}
              >
                <X className="w-4 h-4 sm:w-5 sm:h-5 stroke-[2.5]" />
              </button>
            </div>
            <form onSubmit={handleSave} className="p-4 sm:p-6 overflow-y-auto flex-1 min-h-0 space-y-4">
              <div className="form-control">
                <label className="label">
                  <span className="label-text font-semibold">
                    {t("admin.role_name")}
                  </span>
                </label>
                <input
                  type="text"
                  required
                  value={form.name}
                  onChange={(e) => setForm({ ...form, name: e.target.value })}
                  placeholder={t(
                    "admin.role_name_placeholder",
                    "e.g. LIBRARIAN",
                  )}
                  className="input input-bordered w-full focus:input-primary font-mono"
                />
              </div>

              <div className="form-control">
                <label className="label">
                  <span className="label-text font-semibold">
                    {t("admin.description")}
                  </span>
                </label>
                <textarea
                  rows={2}
                  value={form.description}
                  onChange={(e) =>
                    setForm({ ...form, description: e.target.value })
                  }
                  placeholder={t(
                    "admin.role_desc_placeholder",
                    "Role description and scope",
                  )}
                  className="textarea textarea-bordered w-full focus:textarea-primary text-sm"
                />
              </div>

              {!(
                modalMode === "edit" &&
                (selectedRole?.is_admin ||
                  selectedRole?.is_banned ||
                  selectedRole?.name?.toUpperCase() === "GUEST")
              ) && (
                <div className="form-control">
                  <label className="label cursor-pointer justify-start gap-3">
                    <input
                      type="checkbox"
                      checked={form.auto_assign}
                      onChange={(e) =>
                        setForm({ ...form, auto_assign: e.target.checked })
                      }
                      className="checkbox checkbox-primary checkbox-sm"
                    />
                    <div>
                      <span className="label-text font-semibold">
                        {t("admin.role_auto_assign")}
                      </span>
                      <p className="text-xs text-base-content/60">
                        {t("admin.role_auto_assign_desc")}
                      </p>
                    </div>
                  </label>
                </div>
              )}

              <div className="modal-action border-t border-base-200 pt-4 mt-6">
                <button
                  type="button"
                  onClick={() => setShowModal(false)}
                  className="btn btn-ghost"
                >
                  {t("common.cancel", "Cancel")}
                </button>
                <button
                  type="submit"
                  disabled={saving}
                  className="btn btn-primary"
                >
                  {saving ? (
                    <span className="loading loading-spinner"></span>
                  ) : modalMode === "create" ? (
                    t("admin.role_create_action", "Create Role")
                  ) : (
                    t("admin.save_changes", "Save Changes")
                  )}
                </button>
              </div>
            </form>
          </div>
          <form method="dialog" className="modal-backdrop">
            <button onClick={() => setShowModal(false)}>
              {t("common.close", "close")}
            </button>
          </form>
        </dialog>
      )}

      {/* Delete Confirmation Modal */}
      {roleToDelete && (
        <dialog className="modal modal-open">
          <div className="modal-box max-w-sm max-h-[80dvh] sm:max-h-[85vh] p-0 overflow-hidden flex flex-col rounded-2xl sm:rounded-3xl border border-error/20 bg-base-100 shadow-2xl">
            {/* Fixed Header */}
            <div className="px-4 sm:px-6 py-3.5 sm:py-4 border-b border-base-200 flex items-center justify-between gap-3 shrink-0 bg-base-100">
              <div className="flex items-center gap-2.5 min-w-0">
                <div className="w-8 h-8 rounded-lg bg-error/10 text-error flex items-center justify-center shrink-0">
                  <AlertCircle className="w-4 h-4" />
                </div>
                <h3 className="font-bold text-base sm:text-lg leading-tight truncate">
                  {t("admin.role_delete_title", "Delete Role?")}
                </h3>
              </div>
              <button
                type="button"
                onClick={() => setRoleToDelete(null)}
                className="btn btn-ghost btn-circle btn-sm -mr-1.5 text-base-content/70 hover:text-base-content shrink-0"
                aria-label={t("common.close", "Close")}
              >
                <X className="w-4 h-4 sm:w-5 sm:h-5 stroke-[2.5]" />
              </button>
            </div>

            {/* Scrollable Body */}
            <div className="p-4 sm:p-6 overflow-y-auto flex-1 min-h-0 space-y-4">
              <p className="text-sm text-base-content/70">
                <Trans
                  i18nKey="admin.role_delete_confirm"
                  values={{ name: roleToDelete.name }}
                  defaults="Are you sure you want to delete role <bold>{{name}}</bold>? Users assigned this role will lose its permissions."
                  components={{
                    bold: <span className="font-bold text-base-content" />,
                  }}
                />
              </p>
              <div className="modal-action border-t border-base-200 pt-4 mt-6">
                <button
                  type="button"
                  onClick={() => setRoleToDelete(null)}
                  className="btn btn-ghost flex-1"
                >
                  {t("common.cancel", "Cancel")}
                </button>
                <button
                  type="button"
                  onClick={confirmDelete}
                  disabled={saving}
                  className="btn btn-error text-white flex-1"
                >
                  {saving ? (
                    <span className="loading loading-spinner"></span>
                  ) : (
                    t("common.delete", "Delete")
                  )}
                </button>
              </div>
            </div>
          </div>
          <form
            method="dialog"
            className="modal-backdrop"
            onClick={() => setRoleToDelete(null)}
          >
            <button type="button">{t("common.close", "close")}</button>
          </form>
        </dialog>
      )}
    </div>
  );
}
