import { Dialog } from "@headlessui/react";
import { XMarkIcon } from "@heroicons/react/24/outline";
import { useTranslation } from "react-i18next";
import { useLayoutEffect, useMemo, useRef } from "react";
import type { ReactNode, Ref, RefObject } from "react";
import {
  formFieldSelector,
  pickConnected,
  primaryActionSelector,
} from "../../utils/dialog-focus";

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
  children: ReactNode;
}

/** 通用对话框，负责初始焦点、焦点困留与关闭后的焦点归还。 */
export function Modal({
  open,
  title,
  onClose,
  busy = false,
  initialFocus,
  returnFocus,
  fallbackFocus,
  titleRef,
  children,
}: ModalProps) {
  const { t } = useTranslation();
  const panelRef = useRef<HTMLDivElement>(null);
  const focusCallbacks = useRef({ returnFocus, fallbackFocus });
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
    const openedFrom =
      active instanceof HTMLElement && active !== document.body
        ? active
        : null;
    return () => {
      pendingReturn.current = requestAnimationFrame(() => {
        const { returnFocus, fallbackFocus } = focusCallbacks.current;
        pickConnected(
          returnFocus ? returnFocus() : openedFrom,
          fallbackFocus?.(),
        )?.focus();
      });
    };
  }, [open]);

  return (
    <Dialog
      open={open}
      onClose={() => {
        if (!busy) onClose();
      }}
      initialFocus={initialTarget}
      className="relative z-30"
    >
      <div className="fixed inset-0 bg-black/50" aria-hidden="true" />
      <div className="fixed inset-0 overflow-y-auto">
        <div className="flex min-h-full items-center justify-center p-4">
          <Dialog.Panel
            ref={panelRef}
            className="w-full max-w-md rounded-2xl bg-white p-5 shadow-xl dark:bg-gray-800 sm:p-6"
            aria-busy={busy}
          >
            <div className="mb-5 flex items-start justify-between gap-3">
              <Dialog.Title
                ref={titleRef}
                tabIndex={-1}
                className="text-lg font-semibold"
              >
                {title}
              </Dialog.Title>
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
            {children}
          </Dialog.Panel>
        </div>
      </div>
    </Dialog>
  );
}
