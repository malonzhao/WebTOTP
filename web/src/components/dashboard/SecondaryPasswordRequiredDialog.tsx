import { useTranslation } from "react-i18next";
import { Modal } from "../common/Modal";
import { UnmountSignal } from "../common/UnmountSignal";

/** 引导设置二级密码对话框的属性。 */
interface SecondaryPasswordRequiredDialogProps {
  open: boolean;
  onClose: () => void;
  onGoToSettings: () => void;
  onClosed: () => void;
  returnFocus: () => HTMLElement | null;
}

/** 说明需先设置二级密码才能显示明文，并提供前往设置入口的对话框。 */
export function SecondaryPasswordRequiredDialog({
  open,
  onClose,
  onGoToSettings,
  onClosed,
  returnFocus,
}: SecondaryPasswordRequiredDialogProps) {
  const { t } = useTranslation();

  return (
    <Modal
      open={open}
      title={t("privacy.requiredTitle")}
      onClose={onClose}
      returnFocus={returnFocus}
    >
      <UnmountSignal onUnmount={onClosed} />
      <p className="text-sm text-gray-600 dark:text-gray-300">
        {t("privacy.requiredBody")}
      </p>
      <div className="mt-6 flex justify-end gap-3">
        <button type="button" className="btn-secondary" onClick={onClose}>
          {t("common.cancel")}
        </button>
        <button type="button" className="btn-primary" onClick={onGoToSettings}>
          {t("privacy.goToSettings")}
        </button>
      </div>
    </Modal>
  );
}
