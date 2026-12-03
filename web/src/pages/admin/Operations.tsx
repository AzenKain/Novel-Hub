import { useDocumentTitle } from "@/hooks/useDocumentTitle";
import { useAuthStore } from "@/stores";
import { hasPermission } from "@/utils/permission";
import {
  Archive,
  CalendarClock,
  ListTodo,
  RefreshCw,
  ScrollText,
  ShieldCheck,
} from "lucide-react";
import React, { Suspense, useState } from "react";
import { useTranslation } from "react-i18next";
import { useQueryClient, useIsFetching } from "@tanstack/react-query";
import { toast } from "react-toastify";

const AuditTab = React.lazy(() =>
  import("@/components/admin/operations/AuditTab").then((m) => ({
    default: m.AuditTab,
  })),
);
const BackupsTab = React.lazy(() =>
  import("@/components/admin/operations/BackupsTab").then((m) => ({
    default: m.BackupsTab,
  })),
);
const JobsTab = React.lazy(() =>
  import("@/components/admin/operations/JobsTab").then((m) => ({
    default: m.JobsTab,
  })),
);
const LogsTab = React.lazy(() =>
  import("@/components/admin/operations/LogsTab").then((m) => ({
    default: m.LogsTab,
  })),
);
const SchedulesTab = React.lazy(() =>
  import("@/components/admin/operations/SchedulesTab").then((m) => ({
    default: m.SchedulesTab,
  })),
);

export function Operations() {
  const { t } = useTranslation();
  useDocumentTitle(t("admin.operations.title", "Operations"));
  const queryClient = useQueryClient();
  const isFetching = useIsFetching({ queryKey: ["operations"] }) > 0;
  const user = useAuthStore((state) => state.user);
  const canReadJobs = hasPermission(user, "job.read");
  const canManageJobs = hasPermission(user, "job.manage");
  const canReadLogs = hasPermission(user, "system.log.read");
  const canBackup = hasPermission(user, "system.backup");
  const tabs = [
    ...(canReadJobs ? [{ id: "jobs", icon: ListTodo }] : []),
    ...(canReadJobs || canManageJobs
      ? [{ id: "schedules", icon: CalendarClock }]
      : []),
    ...(canReadLogs ? [{ id: "logs", icon: ScrollText }] : []),
    ...(canBackup ? [{ id: "backups", icon: Archive }] : []),
    ...(canReadLogs ? [{ id: "audit", icon: ShieldCheck }] : []),
  ];
  const [active, setActive] = useState(tabs[0]?.id || "jobs");

  const handleRefresh = async () => {
    await queryClient.invalidateQueries({ queryKey: ["operations"] });
    toast.info(t("common.refreshed", "Data refreshed"));
  };

  return (
    <div className="flex flex-col h-full bg-base-100 font-sans">
      <header className="px-4 py-4 sm:px-6 lg:px-8 lg:py-6 border-b border-base-200 flex flex-row items-center justify-between gap-3 sm:gap-4 bg-base-100/50 backdrop-blur-xl sticky top-0 z-10">
        <div className="min-w-0 flex-1">
          <h1 className="text-xl sm:text-2xl font-bold tracking-tight">
            {t("admin.operations.title")}
          </h1>
          <p className="text-xs sm:text-sm text-base-content/60 mt-0.5 sm:mt-1 line-clamp-1 sm:line-clamp-none">
            {t("admin.operations.description")}
          </p>
        </div>
        <button
          type="button"
          onClick={handleRefresh}
          className="btn btn-square btn-ghost btn-sm sm:btn-md shrink-0"
          title={t("admin.operations.refresh", "Refresh")}
          aria-label={t("admin.operations.refresh", "Refresh")}
          disabled={isFetching}
        >
          <RefreshCw
            aria-hidden="true"
            className={`h-4 w-4 sm:h-5 sm:w-5 ${isFetching ? "animate-spin" : ""}`}
          />
        </button>
      </header>

      <div className="flex-1 overflow-auto p-4 sm:p-6 lg:p-8">
        <div className="max-w-7xl mx-auto w-full space-y-3.5">
          <div
            role="tablist"
            aria-label={t("admin.operations.title", "Operations")}
            className="flex items-center gap-1.5 bg-base-200/50 p-1.5 rounded-2xl border border-base-200 w-fit flex-wrap"
          >
            {tabs.map((tab) => {
              const Icon = tab.icon;
              const isActive = active === tab.id;
              return (
                <button
                  type="button"
                  key={tab.id}
                  id={`ops-tab-${tab.id}`}
                  role="tab"
                  aria-selected={isActive}
                  aria-controls={`ops-panel-${tab.id}`}
                  className={`flex items-center gap-2 px-3.5 py-2 rounded-xl text-xs font-bold transition-all ${
                    isActive
                      ? "bg-base-100 text-primary shadow-sm border border-base-200"
                      : "text-base-content/70 hover:text-base-content hover:bg-base-100/50"
                  }`}
                  onClick={() => setActive(tab.id)}
                >
                  <Icon className="w-4 h-4" aria-hidden="true" />
                  {t(`admin.operations.tabs.${tab.id}`)}
                </button>
              );
            })}
          </div>

          {/* Active Tab Content */}
          <div
            id={`ops-panel-${active}`}
            role="tabpanel"
            aria-labelledby={`ops-tab-${active}`}
          >
            <Suspense
              fallback={
                <div className="flex justify-center py-12">
                  <span className="loading loading-spinner loading-md text-primary" />
                </div>
              }
            >
              {active === "jobs" && canReadJobs && <JobsTab />}
              {active === "schedules" && (canReadJobs || canManageJobs) && (
                <SchedulesTab />
              )}
              {active === "logs" && canReadLogs && <LogsTab />}
              {active === "backups" && canBackup && <BackupsTab />}
              {active === "audit" && canReadLogs && <AuditTab />}
            </Suspense>
          </div>
        </div>
      </div>
    </div>
  );
}
