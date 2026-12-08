import { memo, useEffect, useRef, useState } from "react";
import type { MouseEvent } from "react";
import { Menu } from "@headlessui/react";
import { useTranslation } from "react-i18next";
import {
  CheckIcon,
  DocumentDuplicateIcon,
  EllipsisHorizontalIcon,
  ExclamationTriangleIcon,
  EyeIcon,
  EyeSlashIcon,
} from "@heroicons/react/24/outline";
import type { UserPlatformWithPlatform } from "../../types";
import { useUserPlatformsStore } from "../../stores/user-platforms.store";
import { useOtpClock } from "../../stores/otp-clock.store";
import { usePrivacyStore } from "../../stores/privacy.store";
import { Tooltip } from "../common/Tooltip";
import { monotonicNow, wallNow } from "../../utils/clock";
import { avatarColor, avatarInitial } from "../../utils/avatar";
import { copyCode } from "../../utils/copy-code";
import { MASKED_CODE, displayAccount } from "../../utils/privacy";
import type { Notice } from "../../utils/privacy";
import {
  codeView,
  countdownKey,
  isExpiring,
  otpRemainingSeconds,
  splitCode,
} from "../../utils/otp-display";

/** 复制成功后按钮显示对勾的时长，单位毫秒。 */
const COPIED_MS = 1500;

/** 验证码卡片的属性。 */
interface AccountCardProps {
  item: UserPlatformWithPlatform;
  announce: (notice: Notice) => void;
  onEdit: (item: UserPlatformWithPlatform, trigger: HTMLElement | null) => void;
  onDelete: (item: UserPlatformWithPlatform, trigger: HTMLElement | null) => void;
  onToggleReveal: (item: UserPlatformWithPlatform, trigger: HTMLElement) => void;
}

/** 单个绑定的验证码卡片，只订阅自己的验证码条目与倒计时时钟。 */
export const AccountCard = memo(function AccountCard({
  item,
  announce,
  onEdit,
  onDelete,
  onToggleReveal,
}: AccountCardProps) {
  const { t, i18n } = useTranslation();
  const entry = useUserPlatformsStore((state) => state.otpData.get(item.id));
  const unavailable = useUserPlatformsStore((state) =>
    state.undecryptable.has(item.id),
  );
  const refreshing = useUserPlatformsStore((state) =>
    state.refreshingPlatforms.has(item.id),
  );
  const now = useOtpClock((state) => state.now);
  const revealed = usePrivacyStore((state) => state.revealed.has(item.id));
  const menuButtonRef = useRef<HTMLButtonElement>(null);
  const [copied, setCopied] = useState(false);
  const copiedTimer = useRef<ReturnType<typeof setTimeout>>(undefined);
  const tokenRef = useRef<HTMLParagraphElement>(null);
  useEffect(() => () => clearTimeout(copiedTimer.current), []);
  const { seconds, fraction, token, visible } = codeView(
    entry,
    unavailable,
    Math.max(now, monotonicNow()),
    wallNow(),
  );
  const copy = async () => {
    if (!otpRemainingSeconds(entry, Math.max(now, monotonicNow()), wallNow()))
      return;
    try {
      await copyCode(entry?.token || "");
      announce({
        key: "dashboard.copiedAccount",
        maskedKey: "dashboard.copiedCode",
        account: item.accountName,
        bindingId: item.id,
      });
      setCopied(true);
      clearTimeout(copiedTimer.current);
      copiedTimer.current = setTimeout(() => setCopied(false), COPIED_MS);
    } catch {
      announce(t("dashboard.copyFailed"));
    }
  };
  const onBoxClick = (event: MouseEvent<HTMLDivElement>) => {
    if (!visible) return;
    if (event.target instanceof Element && event.target.closest("button"))
      return;
    const selection = window.getSelection();
    const root = tokenRef.current;
    if (
      selection &&
      !selection.isCollapsed &&
      selection.toString() &&
      root &&
      ((selection.anchorNode && root.contains(selection.anchorNode)) ||
        (selection.focusNode && root.contains(selection.focusNode)))
    )
      return;
    void copy();
  };

  return (
    <article className="flex flex-col rounded-xl border border-gray-200 bg-white p-5 dark:border-gray-700 dark:bg-gray-800">
      <div className="mb-4 flex flex-1 items-start justify-between gap-2">
        <div className="flex min-w-0 items-start gap-3">
          <div
            className={`grid h-10 w-10 shrink-0 place-items-center rounded-lg font-semibold ${avatarColor(item.platform?.name)}`}
            aria-hidden="true"
          >
            {avatarInitial(item.platform?.name)}
          </div>
          <div className="min-w-0">
            <h3 className="break-words font-semibold">
              {item.platform?.name || t("dashboard.unknownPlatform")}
            </h3>
            <p className="mt-1 break-all text-sm text-gray-600 dark:text-gray-300">
              {displayAccount(item.accountName, revealed)}
            </p>
          </div>
        </div>
        <div className="-mr-2 -mt-2 flex shrink-0 gap-2">
          <Tooltip
            label={t(revealed ? "privacy.hideCard" : "privacy.showCard")}
          >
            <button
              type="button"
              data-binding-reveal={item.id}
              className={`icon-button${revealed ? " bg-primary-50 text-primary-700 ring-1 ring-inset ring-primary-600 hover:bg-primary-100 dark:bg-primary-950 dark:text-primary-200 dark:ring-primary-400 dark:hover:bg-primary-900" : ""}`}
              aria-label={t(
                revealed ? "privacy.hideCardFor" : "privacy.showCardFor",
                { account: item.accountName },
              )}
              onClick={(event) => onToggleReveal(item, event.currentTarget)}
            >
              {revealed ? (
                <EyeSlashIcon className="h-5 w-5" aria-hidden="true" />
              ) : (
                <EyeIcon className="h-5 w-5" aria-hidden="true" />
              )}
            </button>
          </Tooltip>
          <Menu as="div" className="relative">
            <Menu.Button
              ref={menuButtonRef}
              data-binding-actions={item.id}
              className="icon-button"
              aria-label={t("dashboard.accountActions", {
                account: item.accountName,
              })}
            >
              <EllipsisHorizontalIcon className="h-5 w-5" aria-hidden="true" />
            </Menu.Button>
            <Menu.Items className="absolute right-0 z-20 w-56 rounded-lg border border-gray-200 bg-white p-1 shadow-lg focus:outline-none dark:border-gray-600 dark:bg-gray-800">
              <Menu.Item>
                {({ active }) => (
                  <button
                    className={`menu-action text-gray-700 dark:text-gray-200 ${active ? "bg-gray-100 dark:bg-gray-700" : ""}`}
                    onClick={() => onEdit(item, menuButtonRef.current)}
                  >
                    {t("dashboard.editBinding")}
                  </button>
                )}
              </Menu.Item>
              <Menu.Item>
                {({ active }) => (
                  <button
                    className={`menu-action text-danger-700 dark:text-danger-300 ${active ? "bg-danger-50 dark:bg-danger-950" : ""}`}
                    onClick={() => onDelete(item, menuButtonRef.current)}
                  >
                    {t("dashboard.deleteBinding")}
                  </button>
                )}
              </Menu.Item>
              <p className="border-t border-gray-200 px-3 py-2 text-xs text-gray-600 dark:border-gray-600 dark:text-gray-300">
                {t("dashboard.boundAt", {
                  date: new Date(item.createdAt).toLocaleDateString(i18n.language),
                })}
              </p>
            </Menu.Items>
          </Menu>
        </div>
      </div>
      <div
        className={`relative flex items-center justify-between gap-2 overflow-hidden rounded-lg bg-gray-50 p-3 dark:bg-gray-900 ${visible ? "cursor-pointer" : ""}`}
        onClick={onBoxClick}
      >
        <p
          ref={tokenRef}
          className={`select-text whitespace-nowrap font-mono text-3xl font-semibold tabular-nums tracking-wider ${unavailable ? "text-gray-400 dark:text-gray-500" : visible && !revealed ? "text-gray-600 dark:text-gray-300" : "text-primary-700 dark:text-primary-300"}`}
          role={visible ? "img" : undefined}
          aria-label={visible ? token : undefined}
        >
          {visible && token ? (
            <>
              <span>{revealed ? splitCode(token)[0] : MASKED_CODE[0]}</span>
              <span className="ml-[0.35em]">
                {revealed ? splitCode(token)[1] : MASKED_CODE[1]}
              </span>
            </>
          ) : (
            "— — —"
          )}
        </p>
        <button
          type="button"
          className="icon-button text-primary-700 dark:text-primary-300"
          disabled={!visible}
          onClick={() => void copy()}
          aria-label={t("dashboard.copyAccount", {
            account: item.accountName,
          })}
        >
          {copied ? (
            <CheckIcon className="h-5 w-5" aria-hidden="true" />
          ) : (
            <DocumentDuplicateIcon className="h-5 w-5" aria-hidden="true" />
          )}
        </button>
        <div
          className="absolute inset-x-0 bottom-0 h-[3px] bg-gray-200 dark:bg-gray-700"
          aria-hidden="true"
        >
          {fraction > 0 && (
            <div
              key={token}
              className={`h-full origin-left transition-transform duration-1000 ease-linear ${isExpiring(seconds) ? "bg-amber-800 dark:bg-amber-300" : "bg-primary-600 dark:bg-primary-400"}`}
              style={{ transform: `scaleX(${fraction})` }}
            />
          )}
        </div>
      </div>
      {unavailable ? (
        <p className="mt-3 flex items-start gap-1.5 text-sm font-medium text-amber-800 dark:text-amber-300">
          <ExclamationTriangleIcon
            className="mt-0.5 h-4 w-4 shrink-0"
            aria-hidden="true"
          />
          {t("dashboard.codeUndecryptable")}
        </p>
      ) : (
        <p
          className={`mt-3 text-sm tabular-nums ${isExpiring(seconds) ? "font-medium text-amber-800 dark:text-amber-300" : "text-gray-600 dark:text-gray-300"}`}
        >
          {seconds > 0
            ? t(countdownKey(seconds, refreshing), { count: seconds })
            : t(countdownKey(seconds, refreshing))}
        </p>
      )}
    </article>
  );
});
