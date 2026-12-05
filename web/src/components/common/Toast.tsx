import { useCallback, useEffect, useRef, useState } from "react";
import type { FocusEvent } from "react";
import { Transition } from "@headlessui/react";

/** 提示气泡上的操作按钮，focusWithin 表示激活时焦点是否在气泡内。 */
export interface ToastAction {
  label: string;
  onActivate: (focusWithin: boolean) => void;
}

/** 提示气泡的属性。 */
interface ToastProps {
  message: string;
  action?: ToastAction | null;
  onHoldChange?: (held: boolean) => void;
}

/** 固定在页面底部的提示气泡，可带一个操作按钮并在有操作时报告指针悬停或焦点停留，消息为空时淡出。 */
export function Toast({ message, action, onHoldChange }: ToastProps) {
  const interactive = Boolean(message && action);
  const [shown, setShown] = useState(message);
  const [shownAction, setShownAction] = useState(action);
  if (message && message !== shown) setShown(message);
  if (message && action !== shownAction) setShownAction(action);
  const cardRef = useRef<HTMLDivElement>(null);
  const pointerHeld = useRef(false);
  const focusHeld = useRef(false);
  const reportedHeld = useRef(false);
  const holdChange = useRef(onHoldChange);

  useEffect(() => {
    holdChange.current = onHoldChange;
  }, [onHoldChange]);

  const report = () => {
    const held = interactive && (pointerHeld.current || focusHeld.current);
    if (held === reportedHeld.current) return;
    reportedHeld.current = held;
    holdChange.current?.(held);
  };

  const release = useCallback(() => {
    pointerHeld.current = false;
    focusHeld.current = false;
    if (!reportedHeld.current) return;
    reportedHeld.current = false;
    holdChange.current?.(false);
  }, []);

  useEffect(() => {
    if (!interactive) {
      release();
      return;
    }
    if (!pointerHeld.current && !focusHeld.current) return;
    reportedHeld.current = true;
    holdChange.current?.(true);
  }, [interactive, message, action, release]);

  const onBlur = (event: FocusEvent<HTMLDivElement>) => {
    const next = event.relatedTarget;
    if (next instanceof Node && event.currentTarget.contains(next)) return;
    focusHeld.current = false;
    report();
  };

  return (
    <div
      role="status"
      aria-live="polite"
      className="pointer-events-none fixed bottom-4 left-4 right-24 z-40 sm:inset-x-0 sm:bottom-6 sm:mx-auto sm:w-fit sm:max-w-md"
    >
      <Transition show={Boolean(message)} afterLeave={release}>
        <div
          ref={cardRef}
          className={`toast-card flex items-center gap-3 rounded-lg bg-gray-900 px-4 py-3 text-sm text-white shadow-lg transition duration-200 ease-out data-[closed]:opacity-0 data-[leave]:duration-100 data-[leave]:ease-in dark:bg-gray-100 dark:text-gray-900${interactive ? " pointer-events-auto" : ""}`}
          onPointerEnter={() => {
            if (!interactive) return;
            pointerHeld.current = true;
            report();
          }}
          onPointerLeave={() => {
            pointerHeld.current = false;
            report();
          }}
          onFocus={() => {
            if (!interactive) return;
            focusHeld.current = true;
            report();
          }}
          onBlur={onBlur}
        >
          <span className="min-w-0 flex-1 break-words">{shown}</span>
          {shownAction && (
            <button
              type="button"
              className="btn-secondary shrink-0"
              onClick={() =>
                shownAction.onActivate(
                  cardRef.current?.contains(document.activeElement) ?? false,
                )
              }
            >
              {shownAction.label}
            </button>
          )}
        </div>
      </Transition>
    </div>
  );
}
