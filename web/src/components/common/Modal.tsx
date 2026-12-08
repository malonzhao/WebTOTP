import {
  Dialog,
  DialogBackdrop,
  DialogPanel,
  DialogTitle,
} from "@headlessui/react";
import { XMarkIcon } from "@heroicons/react/24/outline";
import { useTranslation } from "react-i18next";
import { useCallback, useLayoutEffect, useMemo, useRef } from "react";
import type { ReactNode, Ref, RefObject } from "react";
import {
  formFieldSelector,
  pickConnected,
  primaryActionSelector,
} from "../../utils/dialog-focus";
import { UnmountSignal } from "./UnmountSignal";

/** 对话框的属性。 */
interface ModalProps {
  open: boolean;
  title: string;
  onClose: () => void;
  busy?: boolean;
  initialFocus?: RefObject<HTMLElement | null>;
  returnFocus?: () => HTMLElement | null;
  fallbackFocus?: () => HTMLElement | null;
  titleRef?: Ref<HTMLHeadingElement>;
  scrollBody?: boolean;
  children: ReactNode;
}

/** 通用对话框，负责进出场过渡、初始焦点、焦点困留与离场结束后的焦点归还。 */
export function Modal({
  open,
  title,
  onClose,
  busy = false,
  initialFocus,
  returnFocus,
  fallbackFocus,
  titleRef,
  scrollBody = true,
  children,
}: ModalProps) {
  const { t } = useTranslation();
  const panelRef = useRef<HTMLDivElement>(null);
  const focusCallbacks = useRef({ returnFocus, fallbackFocus });
  const openedFrom = useRef<HTMLElement | null>(null);
  const pendingReturn = useRef(0);
  const initialTarget = useMemo(
    () => ({
      get current(): HTMLElement | null {
        const panel = panelRef.current;
        return (
          initialFocus?.current ??
          panel?.querySelector<HTMLElement>(formFieldSelector) ??
          panel?.querySelector<HTMLElement>(primaryActionSelector) ??
          null
        );
      },
    }),
    [initialFocus],
  );

  useLayoutEffect(() => {
    focusCallbacks.current = { returnFocus, fallbackFocus };
  });

  useLayoutEffect(() => {
    if (!open) return;
    cancelAnimationFrame(pendingReturn.current);
    const active = document.activeElement;
    if (panelRef.current?.contains(active)) return;
    openedFrom.current =
      active instanceof HTMLElement && active !== document.body
        ? active
        : null;
  }, [open]);

  const restoreFocus = useCallback(() => {
    cancelAnimationFrame(pendingReturn.current);
    pendingReturn.current = requestAnimationFrame(() => {
      const { returnFocus, fallbackFocus } = focusCallbacks.current;
      pickConnected(
        returnFocus ? returnFocus() : openedFrom.current,
        fallbackFocus?.(),
      )?.focus();
    });
  }, []);

  return (
    <Dialog
      open={open}
      onClose={() => {
        if (!busy) onClose();
      }}
      initialFocus={initialTarget}
      className="relative z-30"
    >
      <UnmountSignal onUnmount={restoreFocus} />
      <DialogBackdrop
        transition
        className="fixed inset-0 bg-black/50 transition-opacity duration-200 ease-out data-[closed]:opacity-0 data-[leave]:duration-150 data-[leave]:ease-in"
      />
      <div className="fixed inset-0 overflow-y-auto">
        <div className="flex min-h-full items-center justify-center p-4">
          <DialogPanel
            ref={panelRef}
            transition
            className="flex max-h-[calc(100dvh-2rem)] w-full max-w-md flex-col rounded-2xl bg-white p-5 shadow-xl transition duration-200 ease-out data-[closed]:scale-95 data-[closed]:opacity-0 data-[leave]:duration-150 data-[leave]:ease-in dark:bg-gray-800 sm:p-6"
            aria-busy={busy}
          >
            <div className="mb-5 flex shrink-0 items-start justify-between gap-3">
              <DialogTitle
                ref={titleRef}
                tabIndex={-1}
                className="text-lg font-semibold"
              >
                {title}
              </DialogTitle>
              <button
                type="button"
                className="icon-button -mr-2 -mt-2"
                onClick={onClose}
                disabled={busy}
                aria-label={t("common.close")}
              >
                <XMarkIcon className="h-5 w-5" aria-hidden="true" />
              </button>
            </div>
            <div
              className={
                scrollBody
                  ? "-m-1.5 min-h-0 flex-1 overflow-y-auto overscroll-contain p-1.5"
                  : "flex min-h-0 flex-1 flex-col"
              }
            >
              {children}
            </div>
          </DialogPanel>
        </div>
      </div>
    </Dialog>
  );
}
