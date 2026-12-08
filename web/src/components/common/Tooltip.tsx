import { useEffect, useState } from "react";
import type { FocusEvent, ReactNode } from "react";

/** 悬停提示的属性。 */
interface TooltipProps {
  label: string;
  className?: string;
  children: ReactNode;
}

/** 在指针悬停或键盘焦点时于控件左侧显示文字的提示，Escape 关闭且不移动焦点。 */
export function Tooltip({ label, className = "", children }: TooltipProps) {
  const [hovered, setHovered] = useState(false);
  const [focused, setFocused] = useState(false);
  const [dismissed, setDismissed] = useState(false);
  const visible = (hovered || focused) && !dismissed;

  useEffect(() => {
    if (!visible) return;
    const dismiss = (event: KeyboardEvent) => {
      if (event.key === "Escape") setDismissed(true);
    };
    document.addEventListener("keydown", dismiss);
    return () => document.removeEventListener("keydown", dismiss);
  }, [visible]);

  const handleFocus = (event: FocusEvent<HTMLDivElement>) => {
    if (!(event.target instanceof Element)) return;
    if (!event.target.matches(":focus-visible")) return;
    setFocused(true);
    setDismissed(false);
  };

  return (
    <div
      className={`relative flex items-center ${className}`}
      onPointerEnter={() => {
        setHovered(true);
        setDismissed(false);
      }}
      onPointerLeave={() => setHovered(false)}
      onFocus={handleFocus}
      onBlur={() => setFocused(false)}
    >
      <span
        aria-hidden="true"
        className={`absolute right-full top-1/2 z-10 -translate-y-1/2 pr-2 transition-opacity duration-150 ${visible ? "opacity-100" : "pointer-events-none opacity-0"}`}
      >
        <span className="block whitespace-nowrap rounded-md bg-gray-900 px-2 py-1 text-sm text-white dark:bg-gray-100 dark:text-gray-900">
          {label}
        </span>
      </span>
      {children}
    </div>
  );
}
