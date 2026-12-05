import React from 'react';
import { useTranslation } from 'react-i18next';
import { EyeIcon, EyeSlashIcon } from '@heroicons/react/24/outline';

/** 显示/隐藏切换按钮的属性，keepFieldFocus 为 true 时鼠标按下不把焦点移出字段。 */
interface VisibilityToggleProps {
  shown: boolean;
  onToggle: () => void;
  field: string;
  controls: string;
  keepFieldFocus?: boolean;
}

/** 字段右缘的显示/隐藏切换按钮，隐藏时显示睁眼图标，显示时显示闭眼图标。 */
export const VisibilityToggle: React.FC<VisibilityToggleProps> = ({ shown, onToggle, field, controls, keepFieldFocus = false }) => {
  const { t } = useTranslation();
  const Icon = shown ? EyeSlashIcon : EyeIcon;
  return (
    <button
      type="button"
      aria-label={t(shown ? 'auth.hideField' : 'auth.showField', { field })}
      aria-pressed={shown}
      aria-controls={controls}
      onMouseDown={keepFieldFocus ? (e) => e.preventDefault() : undefined}
      onClick={onToggle}
      className="absolute inset-y-0 right-0 flex min-w-11 items-center justify-center rounded-r-lg text-gray-700 hover:text-gray-900 dark:text-gray-200 dark:hover:text-white"
    >
      <Icon className="h-5 w-5" aria-hidden="true" />
    </button>
  );
};
