import type { ComponentProps, ComponentType } from "react";
import { Tooltip } from "./Tooltip";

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
    base: "bg-primary-600 text-white dark:bg-primary-700",
    hover: "hover:bg-primary-700 dark:hover:bg-primary-800",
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
  const inactive = unavailable || busy;
  const classes = variantClasses[variant];

  return (
    <Tooltip label={label} className="pointer-events-auto">
      <button
        type="button"
        aria-label={label}
        aria-disabled={inactive ? "true" : undefined}
        onClick={() => {
          if (inactive) return;
          onActivate();
        }}
        className={`inline-flex items-center justify-center rounded-full shadow-lg transition-colors duration-200 ${classes.size} ${classes.base} ${inactive ? "cursor-not-allowed opacity-50" : `cursor-pointer ${classes.hover}`}`}
      >
        <Icon
          className={`${classes.icon}${busy ? " motion-safe:animate-spin" : ""}`}
          aria-hidden="true"
        />
      </button>
    </Tooltip>
  );
}
