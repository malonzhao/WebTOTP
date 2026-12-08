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
import { usePrivacyStore } from "../stores/privacy.store";
import { useAuthStore } from "../stores/auth.store";
import type { AuthState } from "../stores/auth.store";
import { sessionEndedOrUserChanged } from "../stores/privacy-events";
import { FloatingActionButton } from "../components/common/FloatingActionButton";
import { Modal } from "../components/common/Modal";
import { Toast } from "../components/common/Toast";
import type { ToastAction } from "../components/common/Toast";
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
import { RevealDialog } from "../components/dashboard/RevealDialog";
import type { RevealOutcome } from "../components/dashboard/RevealDialog";
import { SecondaryPasswordRequiredDialog } from "../components/dashboard/SecondaryPasswordRequiredDialog";
import { UserSettingsForm } from "../components/auth/UserSettingsForm";
import type { SettingsTab } from "../components/auth/UserSettingsForm";
import { useOtpTicker } from "../hooks/useOtpTicker";
import { copyCard, showCard } from "../stores/reveal-actions";
import { copyCodeAsync } from "../utils/copy-code";
import { editCloseAction } from "../utils/edit-close";
import { createHoldTimer } from "../utils/hold-timer";
import type { HoldTimer } from "../utils/hold-timer";
import { noticeText, revealGate } from "../utils/privacy";
import type { Notice } from "../utils/privacy";

/** 普通提示的显示时长（毫秒）。 */
const NOTICE_MS = 5000;

/** 删除后可撤销窗口的时长（毫秒）。 */
const UNDO_WINDOW_MS = 8000;

/** 打开二级密码验证对话框的请求：验证后显示、编辑或复制的绑定，触发它的控件，以及复制成功后通知卡片的回调。 */
interface RevealRequest {
  purpose: "show" | "edit" | "copy";
  item: UserPlatformWithPlatform;
  trigger: HTMLElement | null;
  onCopied?: () => void;
}

/** 复制遮罩卡片验证码时取码失败的错误。 */
class CodeUnavailableError extends Error {}

/** 编辑对话框打开时记录的会话快照。 */
type EditSession = Pick<AuthState, "isAuthenticated" | "user" | "tokens">;

/** 打开引导设置二级密码对话框的请求及触发它的控件。 */
interface GuidanceRequest {
  trigger: HTMLElement | null;
}

/** 打开用户设置对话框的请求：选中的分区与关闭后焦点的去向。 */
interface SettingsRequest {
  tab: SettingsTab;
  returnTo: HTMLElement | null;
}

/** 已登录用户的账号仪表盘页面。 */
export default function Dashboard() {
  const { t } = useTranslation();
  const {
    userPlatforms,
    total,
    isLoading,
    listError,
    pendingDeletion,
    loadUserPlatforms,
    commitDeletion,
    undoDeletion,
    sendPendingDeletionKeepalive,
  } = useUserPlatformsStore(
    useShallow((state) => ({
      userPlatforms: state.userPlatforms,
      total: state.total,
      isLoading: state.isLoading,
      listError: state.listError,
      pendingDeletion: state.pendingDeletion,
      loadUserPlatforms: state.loadUserPlatforms,
      commitDeletion: state.commitDeletion,
      undoDeletion: state.undoDeletion,
      sendPendingDeletionKeepalive: state.sendPendingDeletionKeepalive,
    })),
  );
  const loadPlatforms = usePlatformsStore((state) => state.loadPlatforms);
  const revealed = usePrivacyStore((state) => state.revealed);
  const resetSettingsDialog = useAuthStore(
    (state) => state.resetSettingsDialog,
  );
  const { refreshAll, manualRefreshPending } = useOtpTicker(userPlatforms);
  const [search, setSearch] = useState("");
  const [initialized, setInitialized] = useState(false);
  const [notice, setNotice] = useState<Notice>("");
  const [noticeAction, setNoticeAction] = useState<ToastAction | null>(null);
  const noticeTimer = useRef<ReturnType<typeof setTimeout> | undefined>(
    undefined,
  );
  const undoTimer = useRef<HoldTimer | null>(null);
  const focusAfterUndo = useRef<string | null>(null);
  const [bindOpen, setBindOpen] = useState(false);
  const [manageOpen, setManageOpen] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<DeleteTarget | null>(null);
  const [editTarget, setEditTarget] =
    useState<UserPlatformWithPlatform | null>(null);
  const [platformEditor, setPlatformEditor] = useState<PlatformDraft | null>(
    null,
  );
  const [reveal, setReveal] = useState<RevealRequest | null>(null);
  const [guidance, setGuidance] = useState<GuidanceRequest | null>(null);
  const [settings, setSettings] = useState<SettingsRequest | null>(null);
  const [copying, setCopying] = useState<ReadonlySet<string>>(new Set());
  const revealFocus = useRef<HTMLElement | null>(null);
  const afterReveal = useRef<(() => void) | null>(null);
  const revealClosing = useRef(false);
  const revealOpen = useRef(false);
  const showing = useRef(new Set<string>());
  const guidanceFocus = useRef<HTMLElement | null>(null);
  const afterGuidance = useRef<(() => void) | null>(null);
  const settingsFocus = useRef<HTMLElement | null>(null);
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
  const editSession = useRef<EditSession | null>(null);
  const editSaving = useRef(false);
  const pendingEditNotice = useRef(false);
  const editTargetId = editTarget?.id ?? null;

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
  useEffect(
    () => () => {
      clearTimeout(noticeTimer.current);
      undoTimer.current?.cancel();
    },
    [],
  );

  const dismissUndoable = useCallback(() => {
    if (!undoTimer.current) return;
    undoTimer.current.cancel();
    undoTimer.current = null;
    setNotice("");
    setNoticeAction(null);
  }, []);
  const commitUndoable = useCallback(() => {
    dismissUndoable();
    void commitDeletion();
  }, [dismissUndoable, commitDeletion]);
  const announce = useCallback(
    (message: Notice) => {
      pendingEditNotice.current = false;
      clearTimeout(noticeTimer.current);
      if (undoTimer.current) {
        undoTimer.current.cancel();
        undoTimer.current = null;
        void commitDeletion();
      }
      setNotice(message);
      setNoticeAction(null);
      noticeTimer.current = setTimeout(() => setNotice(""), NOTICE_MS);
    },
    [commitDeletion],
  );
  const announceUndoable = useCallback(
    (message: Notice, onUndo: (focusWithin: boolean) => void) => {
      pendingEditNotice.current = false;
      clearTimeout(noticeTimer.current);
      undoTimer.current?.cancel();
      const timer = createHoldTimer(UNDO_WINDOW_MS, () => {
        if (undoTimer.current !== timer) return;
        dismissUndoable();
        void commitDeletion();
      });
      undoTimer.current = timer;
      setNotice(message);
      setNoticeAction({
        label: t("common.undo"),
        onActivate: (focusWithin) => {
          if (undoTimer.current !== timer) return;
          dismissUndoable();
          onUndo(focusWithin);
        },
      });
    },
    [commitDeletion, dismissUndoable, t],
  );
  const holdToast = useCallback((held: boolean) => {
    if (held) undoTimer.current?.hold();
    else undoTimer.current?.release();
  }, []);
  const announceSuccess = useCallback(
    () => announce(t("common.success")),
    [announce, t],
  );
  const onDeleted = useCallback(
    (target: DeleteTarget) => {
      if (target.kind !== "binding") {
        announce(t("dashboard.deleted"));
        return;
      }
      const { item } = target;
      announceUndoable(
        {
          key: "dashboard.deletedUndoable",
          account: usePrivacyStore.getState().plain.get(item.id)?.accountName,
          bindingId: item.id,
        },
        (focusWithin) => {
          if (focusWithin) focusAfterUndo.current = item.id;
          undoDeletion();
        },
      );
    },
    [announce, announceUndoable, undoDeletion, t],
  );
  const dialogOpen =
    bindOpen ||
    manageOpen ||
    deleteTarget !== null ||
    editTarget !== null ||
    platformEditor !== null ||
    reveal !== null ||
    guidance !== null ||
    settings !== null;
  useEffect(() => {
    if (dialogOpen) commitUndoable();
  }, [dialogOpen, commitUndoable]);
  useEffect(() => {
    if (!pendingDeletion) dismissUndoable();
  }, [pendingDeletion, dismissUndoable]);
  useEffect(() => {
    const id = focusAfterUndo.current;
    if (id === null) return;
    focusAfterUndo.current = null;
    const button = document.querySelector<HTMLElement>(
      `[data-binding-actions="${CSS.escape(id)}"]`,
    );
    (button ?? listHeadingRef.current)?.focus();
  }, [userPlatforms]);
  useEffect(() => {
    window.addEventListener("pagehide", sendPendingDeletionKeepalive);
    return () =>
      window.removeEventListener("pagehide", sendPendingDeletionKeepalive);
  }, [sendPendingDeletionKeepalive]);
  const accountAdded = useCallback(() => {
    setSearch("");
    announce(t("dashboard.accountAdded"));
  }, [announce, t]);
  const openEditor = useCallback(
    (item: UserPlatformWithPlatform, trigger: HTMLElement | null) => {
      editFocus.current = {
        trigger,
        fallback: () => listHeadingRef.current,
      };
      const { isAuthenticated, user, tokens } = useAuthStore.getState();
      editSession.current = { isAuthenticated, user, tokens };
      setEditTarget(item);
    },
    [],
  );
  useEffect(() => {
    if (editTargetId === null) return;
    let open = true;
    const check = ({ revealed }: { revealed: ReadonlySet<string> }) => {
      const session = editSession.current;
      const action = editCloseAction({
        open,
        revealed: revealed.has(editTargetId),
        sameSession:
          session !== null &&
          !sessionEndedOrUserChanged(useAuthStore.getState(), session),
        saving: editSaving.current,
        visibility: document.visibilityState,
      });
      if (action === "none") return;
      open = false;
      setEditTarget(null);
      if (action === "closeAndNotify") announce(t("dashboard.editClosedMasked"));
      else if (action === "closeAndNotifyLater") pendingEditNotice.current = true;
    };
    check(usePrivacyStore.getState());
    return usePrivacyStore.subscribe(check);
  }, [editTargetId, announce, t]);
  useEffect(() => {
    const visibilityChanged = () => {
      if (!pendingEditNotice.current || document.visibilityState !== "visible")
        return;
      announce(t("dashboard.editClosedMasked"));
    };
    document.addEventListener("visibilitychange", visibilityChanged);
    return () =>
      document.removeEventListener("visibilitychange", visibilityChanged);
  }, [announce, t]);
  const editSavingChange = useCallback((saving: boolean) => {
    editSaving.current = saving;
  }, []);
  const openSettings = useCallback(
    (tab: SettingsTab, returnTo: HTMLElement | null) => {
      resetSettingsDialog();
      settingsFocus.current = returnTo;
      setSettings({ tab, returnTo });
    },
    [resetSettingsDialog],
  );
  const settingsSuccess = useCallback(() => {
    setSettings(null);
    announce(t("common.success"));
  }, [announce, t]);
  const openGuidance = useCallback((trigger: HTMLElement | null) => {
    guidanceFocus.current = trigger;
    afterGuidance.current = null;
    setGuidance({ trigger });
  }, []);
  const goToSettings = useCallback(() => {
    if (!guidance) return;
    const { trigger } = guidance;
    guidanceFocus.current = null;
    afterGuidance.current = () => openSettings("secondary", trigger);
    setGuidance(null);
  }, [guidance, openSettings]);
  const guidanceClosed = useCallback(() => {
    const next = afterGuidance.current;
    afterGuidance.current = null;
    next?.();
  }, []);
  const requestReveal = useCallback((request: RevealRequest) => {
    if (revealOpen.current) return;
    revealOpen.current = true;
    revealFocus.current = request.trigger;
    afterReveal.current = null;
    setReveal(request);
  }, []);
  const afterRevealClosed = useCallback((next: () => void) => {
    if (revealClosing.current) {
      afterReveal.current = next;
      return;
    }
    revealFocus.current = null;
    next();
  }, []);
  const showThen = useCallback(
    async (
      purpose: "show" | "edit",
      item: UserPlatformWithPlatform,
      trigger: HTMLElement | null,
    ) => {
      if (showing.current.has(item.id)) return;
      showing.current.add(item.id);
      try {
        const result = await showCard(item.id);
        if (result.status === "shown") {
          if (purpose === "edit")
            afterRevealClosed(() => {
              const latest = useUserPlatformsStore
                .getState()
                .userPlatforms.find((entry) => entry.id === item.id);
              openEditor(latest ?? item, trigger);
            });
        } else if (result.status === "needsVerification") {
          afterRevealClosed(() => requestReveal({ purpose, item, trigger }));
        } else if (result.status === "notSet") {
          afterRevealClosed(() => openGuidance(trigger));
        } else if (result.status === "failed") {
          announce(t("dashboard.codeUnavailable"));
        }
      } finally {
        showing.current.delete(item.id);
      }
    },
    [afterRevealClosed, announce, openEditor, openGuidance, requestReveal, t],
  );
  const setCopyBusy = useCallback((id: string, busy: boolean) => {
    setCopying((current) => {
      if (current.has(id) === busy) return current;
      const next = new Set(current);
      if (busy) next.add(id);
      else next.delete(id);
      return next;
    });
  }, []);
  const fetchAndCopy = useCallback(
    (
      item: UserPlatformWithPlatform,
      trigger: HTMLElement | null,
      onCopied: () => void,
    ) => {
      setCopyBusy(item.id, true);
      const fetched = copyCard(item.id);
      const written = copyCodeAsync(
        fetched.then((result) => {
          if (result.status !== "fetched") throw new CodeUnavailableError();
          return result.token;
        }),
      );
      written.catch(() => undefined);
      void (async () => {
        try {
          const result = await fetched;
          if (result.status === "fetched") {
            try {
              await written;
            } catch {
              announce(t("dashboard.copyFailedMasked"));
              return;
            }
            announce({
              key: "dashboard.copiedAccount",
              maskedKey: "dashboard.copiedCode",
              bindingId: item.id,
            });
            onCopied();
          } else if (result.status === "needsVerification") {
            afterRevealClosed(() =>
              requestReveal({ purpose: "copy", item, trigger, onCopied }),
            );
          } else if (result.status === "notSet") {
            afterRevealClosed(() => openGuidance(trigger));
          } else if (result.status === "failed") {
            announce(t("dashboard.codeUnavailable"));
          }
        } finally {
          setCopyBusy(item.id, false);
        }
      })();
    },
    [afterRevealClosed, announce, openGuidance, requestReveal, setCopyBusy, t],
  );
  const closeReveal = useCallback(
    (outcome: RevealOutcome) => {
      if (!reveal) return;
      const { purpose, item, trigger, onCopied } = reveal;
      revealClosing.current = true;
      revealOpen.current = false;
      afterReveal.current = null;
      revealFocus.current = trigger;
      if (outcome === "notSet") {
        revealFocus.current = null;
        afterReveal.current = () => openGuidance(trigger);
      } else if (outcome === "verified") {
        if (purpose === "copy")
          fetchAndCopy(item, trigger, onCopied ?? (() => undefined));
        else void showThen(purpose, item, trigger);
      }
      setReveal(null);
    },
    [reveal, openGuidance, fetchAndCopy, showThen],
  );
  const revealClosed = useCallback(() => {
    revealClosing.current = false;
    const next = afterReveal.current;
    afterReveal.current = null;
    if (next) {
      revealFocus.current = null;
      next();
    }
  }, []);
  const gate = useCallback(
    () =>
      revealGate(
        useAuthStore.getState().user?.hasSecondaryPassword,
        usePrivacyStore.getState().windowOpen(),
      ),
    [],
  );
  const toggleReveal = useCallback(
    (item: UserPlatformWithPlatform, trigger: HTMLElement) => {
      const privacy = usePrivacyStore.getState();
      if (privacy.revealed.has(item.id)) {
        privacy.hide(item.id);
        return;
      }
      const next = gate();
      if (next === "proceed") void showThen("show", item, trigger);
      else if (next === "guide") openGuidance(trigger);
      else requestReveal({ purpose: "show", item, trigger });
    },
    [gate, openGuidance, requestReveal, showThen],
  );
  const editBinding = useCallback(
    (item: UserPlatformWithPlatform, trigger: HTMLElement | null) => {
      if (usePrivacyStore.getState().revealed.has(item.id)) {
        openEditor(item, trigger);
        return;
      }
      const next = gate();
      if (next === "proceed") void showThen("edit", item, trigger);
      else if (next === "guide") openGuidance(trigger);
      else requestReveal({ purpose: "edit", item, trigger });
    },
    [gate, openEditor, openGuidance, requestReveal, showThen],
  );
  const copyMasked = useCallback(
    (
      item: UserPlatformWithPlatform,
      trigger: HTMLElement | null,
      onCopied: () => void,
    ) => {
      const next = gate();
      if (next === "proceed") fetchAndCopy(item, trigger, onCopied);
      else if (next === "guide") openGuidance(trigger);
      else requestReveal({ purpose: "copy", item, trigger, onCopied });
    },
    [gate, fetchAndCopy, openGuidance, requestReveal],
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
        onShowUserSettings={() =>
          openSettings("username", settingsButtonRef.current)
        }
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
        <Toast
          message={noticeText(notice, revealed, (key, params) =>
            t(key, params),
          )}
          action={noticeAction}
          onHoldChange={holdToast}
        />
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
              onToggleReveal={toggleReveal}
              onCopyMasked={copyMasked}
              copying={copying.has(item.id)}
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
        onSavingChange={editSavingChange}
        onSaveError={announce}
        returnFocus={() => editFocus.current.trigger}
        fallbackFocus={() => editFocus.current.fallback()}
      />
      <ConfirmDeleteModal
        target={deleteTarget}
        onClose={() => setDeleteTarget(null)}
        onDeleted={onDeleted}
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
      <RevealDialog
        open={reveal !== null}
        onClose={closeReveal}
        onClosed={revealClosed}
        returnFocus={() => revealFocus.current}
      />
      <SecondaryPasswordRequiredDialog
        open={guidance !== null}
        onClose={() => setGuidance(null)}
        onGoToSettings={goToSettings}
        onClosed={guidanceClosed}
        returnFocus={() => guidanceFocus.current}
      />
      <Modal
        open={settings !== null}
        title={t("auth.userSettings")}
        onClose={() => setSettings(null)}
        returnFocus={() => settingsFocus.current}
      >
        <UserSettingsForm
          defaultTab={settings?.tab}
          onSuccess={settingsSuccess}
        />
      </Modal>
    </div>
  );
}
