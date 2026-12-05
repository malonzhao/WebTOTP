import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useShallow } from "zustand/react/shallow";
import {
  ArrowPathIcon,
  PlusIcon,
  MagnifyingGlassIcon,
} from "@heroicons/react/24/outline";
import type { Platform, UserPlatformWithPlatform } from "../types";
import { useUserPlatformsStore } from "../stores/user-platforms.store";
import { usePlatformsStore } from "../stores/platforms.store";
import { FloatingActionButton } from "../components/common/FloatingActionButton";
import { Toast } from "../components/common/Toast";
import { DashboardHeader } from "../components/dashboard/DashboardHeader";
import { ListAlerts } from "../components/dashboard/ListAlerts";
import { LoadMoreSection } from "../components/dashboard/LoadMoreSection";
import { AccountCard } from "../components/dashboard/AccountCard";
import { BindAccountModal } from "../components/dashboard/BindAccountModal";
import { ConfirmDeleteModal } from "../components/dashboard/ConfirmDeleteModal";
import type { DeleteTarget } from "../components/dashboard/ConfirmDeleteModal";
import { EditBindingModal } from "../components/dashboard/EditBindingModal";
import { PlatformManager } from "../components/dashboard/PlatformManager";
import { PlatformEditor } from "../components/dashboard/PlatformEditor";
import type { PlatformDraft } from "../components/dashboard/PlatformEditor";
import { useOtpTicker } from "../hooks/useOtpTicker";

/** 已登录用户的账号仪表盘页面。 */
export default function Dashboard() {
  const { t } = useTranslation();
  const {
    userPlatforms,
    total,
    isLoading,
    listError,
    loadUserPlatforms,
  } = useUserPlatformsStore(
    useShallow((state) => ({
      userPlatforms: state.userPlatforms,
      total: state.total,
      isLoading: state.isLoading,
      listError: state.listError,
      loadUserPlatforms: state.loadUserPlatforms,
    })),
  );
  const loadPlatforms = usePlatformsStore((state) => state.loadPlatforms);
  const { refreshAll, manualRefreshPending } = useOtpTicker(userPlatforms);
  const [search, setSearch] = useState("");
  const [initialized, setInitialized] = useState(false);
  const [notice, setNotice] = useState("");
  const noticeTimer = useRef<ReturnType<typeof setTimeout> | undefined>(
    undefined,
  );
  const [bindOpen, setBindOpen] = useState(false);
  const [manageOpen, setManageOpen] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<DeleteTarget | null>(null);
  const [editTarget, setEditTarget] =
    useState<UserPlatformWithPlatform | null>(null);
  const [platformEditor, setPlatformEditor] = useState<PlatformDraft | null>(
    null,
  );
  const listHeadingRef = useRef<HTMLHeadingElement>(null);
  const settingsButtonRef = useRef<HTMLButtonElement>(null);
  const managerTitleRef = useRef<HTMLHeadingElement>(null);
  const deleteFocus = useRef<{
    trigger: HTMLElement | null;
    fallback: () => HTMLElement | null;
  }>({ trigger: null, fallback: () => null });
  const editFocus = useRef<{
    trigger: HTMLElement | null;
    fallback: () => HTMLElement | null;
  }>({ trigger: null, fallback: () => null });

  useEffect(() => {
    void loadPlatforms();
  }, [loadPlatforms]);
  useEffect(() => {
    const timer = setTimeout(
      () => {
        void loadUserPlatforms(1, 20, search.trim()).then(() =>
          setInitialized(true),
        );
      },
      search ? 300 : 0,
    );
    return () => clearTimeout(timer);
  }, [search, loadUserPlatforms]);
  useEffect(() => () => clearTimeout(noticeTimer.current), []);

  const announce = useCallback((message: string) => {
    clearTimeout(noticeTimer.current);
    setNotice(message);
    noticeTimer.current = setTimeout(() => setNotice(""), 5000);
  }, []);
  const announceSuccess = useCallback(
    () => announce(t("common.success")),
    [announce, t],
  );
  const announceDeleted = useCallback(
    () => announce(t("dashboard.deleted")),
    [announce, t],
  );
  const accountAdded = useCallback(() => {
    setSearch("");
    announce(t("dashboard.accountAdded"));
  }, [announce, t]);
  const editBinding = useCallback(
    (item: UserPlatformWithPlatform, trigger: HTMLElement | null) => {
      editFocus.current = {
        trigger,
        fallback: () => listHeadingRef.current,
      };
      setEditTarget(item);
    },
    [],
  );
  const deleteBinding = useCallback(
    (item: UserPlatformWithPlatform, trigger: HTMLElement | null) => {
      deleteFocus.current = {
        trigger,
        fallback: () => listHeadingRef.current,
      };
      setDeleteTarget({ kind: "binding", item });
    },
    [],
  );
  const deletePlatform = useCallback((platform: Platform) => {
    const active = document.activeElement;
    deleteFocus.current = {
      trigger: active instanceof HTMLElement && active !== document.body ? active : null,
      fallback: () => managerTitleRef.current,
    };
    setDeleteTarget({ kind: "platform", platform });
  }, []);
  const editPlatform = useCallback(
    (platform?: Platform) =>
      setPlatformEditor(
        platform ? { id: platform.id, name: platform.name } : { name: "" },
      ),
    [],
  );

  return (
    <div className="min-h-screen bg-gray-50 dark:bg-gray-900">
      <DashboardHeader
        announce={announce}
        onShowPlatformsManagement={() => setManageOpen(true)}
        settingsButtonRef={settingsButtonRef}
      />
      <main className="mx-auto max-w-7xl px-4 py-6 sm:px-6 sm:py-8">
        <div className="mb-5">
          <h2
            ref={listHeadingRef}
            tabIndex={-1}
            className="text-xl font-semibold"
          >
            {t("dashboard.boundPlatforms")}
          </h2>
          <p className="mt-1 text-sm text-gray-600 dark:text-gray-300">
            {t("dashboard.subtitle")}
          </p>
        </div>
        <div
          role="group"
          aria-label={t("dashboard.pageActions")}
          className="pointer-events-none fixed bottom-4 right-4 z-10 flex flex-col items-center gap-3 sm:bottom-6 sm:right-6"
        >
          <FloatingActionButton
            label={t("dashboard.refreshAllCodes")}
            icon={ArrowPathIcon}
            variant="secondary"
            unavailable={userPlatforms.length === 0}
            busy={manualRefreshPending}
            onActivate={() => void refreshAll()}
          />
          <FloatingActionButton
            label={t("dashboard.bindPlatform")}
            icon={PlusIcon}
            variant="primary"
            onActivate={() => setBindOpen(true)}
          />
        </div>
        <label htmlFor="account-search" className="sr-only">
          {t("dashboard.searchAccounts")}
        </label>
        <div className="relative mb-3 max-w-xl">
          <MagnifyingGlassIcon
            className="pointer-events-none absolute left-3 top-3 h-5 w-5 text-gray-500 dark:text-gray-300"
            aria-hidden="true"
          />
          <input
            id="account-search"
            type="search"
            value={search}
            maxLength={200}
            onChange={(event) => setSearch(event.target.value)}
            className="field pl-10"
            placeholder={t("dashboard.searchAccounts")}
          />
        </div>
        <p
          className="mb-1 text-sm text-gray-600 dark:text-gray-300"
          role="status"
        >
          {!initialized
            ? t("common.loading")
            : t("dashboard.accountCount", { count: total })}
        </p>
        <ListAlerts
          refreshAll={refreshAll}
          manualRefreshPending={manualRefreshPending}
        />
        <Toast message={notice} />
        <div
          className={`mt-4 grid grid-cols-1 gap-4 transition-opacity sm:grid-cols-2 lg:grid-cols-3${
            initialized && isLoading ? " opacity-60" : ""
          }`}
          aria-busy={isLoading}
        >
          {!initialized &&
            isLoading &&
            Array.from({ length: 6 }, (_, index) => (
              <div
                key={index}
                aria-hidden="true"
                className="h-48 animate-pulse rounded-xl bg-gray-200 dark:bg-gray-800"
              />
            ))}
          {userPlatforms.map((item) => (
            <AccountCard
              key={item.id}
              item={item}
              announce={announce}
              onEdit={editBinding}
              onDelete={deleteBinding}
            />
          ))}
        </div>
        {initialized && !isLoading && !userPlatforms.length && !listError && (
          <div className="rounded-xl border border-dashed border-gray-300 p-8 text-center dark:border-gray-600">
            <h3 className="font-semibold">
              {t(search ? "dashboard.noResults" : "dashboard.emptyTitle")}
            </h3>
            <p className="mt-2 text-sm text-gray-600 dark:text-gray-300">
              {t(search ? "dashboard.trySearch" : "dashboard.emptyHint")}
            </p>
            {search && (
              <button
                className="btn-primary mt-4"
                onClick={() => setSearch("")}
              >
                {t("dashboard.clearSearch")}
              </button>
            )}
          </div>
        )}
        <LoadMoreSection />
      </main>

      <BindAccountModal
        open={bindOpen}
        onClose={() => setBindOpen(false)}
        onAdded={accountAdded}
      />
      <EditBindingModal
        item={editTarget}
        onClose={() => setEditTarget(null)}
        onSaved={announceSuccess}
        returnFocus={() => editFocus.current.trigger}
        fallbackFocus={() => editFocus.current.fallback()}
      />
      <ConfirmDeleteModal
        target={deleteTarget}
        onClose={() => setDeleteTarget(null)}
        onDeleted={announceDeleted}
        returnFocus={() => deleteFocus.current.trigger}
        fallbackFocus={() => deleteFocus.current.fallback()}
      />
      <PlatformManager
        open={manageOpen}
        onClose={() => setManageOpen(false)}
        onEdit={editPlatform}
        onDelete={deletePlatform}
        returnFocus={() => settingsButtonRef.current}
        titleRef={managerTitleRef}
      />
      <PlatformEditor
        target={platformEditor}
        onClose={() => setPlatformEditor(null)}
        onSaved={announceSuccess}
        fallbackFocus={() => managerTitleRef.current}
      />
    </div>
  );
}
