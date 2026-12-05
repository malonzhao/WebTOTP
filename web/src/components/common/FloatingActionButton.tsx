import { useEffect, useState } from "react";
import type { ComponentProps, ComponentType, FocusEvent } from "react";

/** 悬浮操作按钮的属性。 */
interface FloatingActionButtonProps {
  label: string;
  icon: ComponentType<ComponentProps<"svg">>;
  variant: "primary" | "secondary";
  unavailable?: boolean;
  busy?: boolean;
  onActivate: () => void;
}

/** 各变体对应的样式类名。 */
const variantClasses = {
  primary: {
    size: "h-14 w-14",
    icon: "h-6 w-6",
    base: "bg-primary-600 text-white dark:bg-primary-600",
    hover: "hover:bg-primary-700 dark:hover:bg-primary-700",
  },
  secondary: {
    size: "h-12 w-12",
    icon: "h-5 w-5",
    base: "border border-gray-200 bg-white text-gray-700 dark:border-gray-600 dark:bg-gray-800 dark:text-gray-200",
    hover: "hover:bg-gray-100 dark:hover:bg-gray-700",
  },
} as const;

/** 带悬停与键盘焦点提示的圆形纯图标悬浮按钮。 */
export function FloatingActionButton({
  label,
  icon: Icon,
  variant,
  unavailable = false,
  busy = false,
  onActivate,
}: FloatingActionButtonProps) {
  const [hovered, setHovered] = useState(false);
  const [focused, setFocused] = useState(false);
  const [dismissed, setDismissed] = useState(false);
  const inactive = unavailable || busy;
  const visible = (hovered || focused) && !dismissed;
  const classes = variantClasses[variant];

  useEffect(() => {
    if (!visible) return;
    const dismiss = (event: KeyboardEvent) => {
      if (event.key === "Escape") setDismissed(true);
    };
    document.addEventListener("keydown", dismiss);
    return () => document.removeEventListener("keydown", dismiss);
  }, [visible]);

  const handleFocus = (event: FocusEvent<HTMLButtonElement>) => {
    if (!event.currentTarget.matches(":focus-visible")) return;
    setFocused(true);
    setDismissed(false);
  };

  return (
    <div
      className="pointer-events-auto relative flex items-center"
      onPointerEnter={() => {
        setHovered(true);
        setDismissed(false);
      }}
      onPointerLeave={() => setHovered(false)}
    >
      <span
        aria-hidden="true"
        className={`absolute right-full top-1/2 -translate-y-1/2 pr-2 transition-opacity duration-150 ${visible ? "opacity-100" : "pointer-events-none opacity-0"}`}
      >
        <span className="block whitespace-nowrap rounded-md bg-gray-900 px-2 py-1 text-sm text-white dark:bg-gray-100 dark:text-gray-900">
          {label}
        </span>
      </span>
      <button
        type="button"
        aria-label={label}
        aria-disabled={inactive ? "true" : undefined}
        onClick={() => {
          if (inactive) return;
          onActivate();
        }}
        onFocus={handleFocus}
        onBlur={() => setFocused(false)}
        className={`inline-flex items-center justify-center rounded-full shadow-lg transition-colors duration-200 ${classes.size} ${classes.base} ${inactive ? "cursor-not-allowed opacity-50" : `cursor-pointer ${classes.hover}`}`}
      >
        <Icon
          className={`${classes.icon}${busy ? " motion-safe:animate-spin" : ""}`}
          aria-hidden="true"
        />
      </button>
    </div>
  );
}
