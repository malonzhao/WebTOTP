/** 编辑对话框对其卡片遮罩的处置：不处理、关闭、关闭并立即提示、关闭并在页面可见后提示。 */
export type EditCloseAction = "none" | "close" | "closeAndNotify" | "closeAndNotifyLater";

/** 判定编辑对话框是否因卡片遮罩关闭所需的输入。 */
export interface EditCloseInput {
  open: boolean;
  revealed: boolean;
  sameSession: boolean;
  saving: boolean;
  visibility: DocumentVisibilityState;
}

/** 按编辑对话框与其卡片的当前状态决定是否关闭以及何时提示。 */
export function editCloseAction({
  open,
  revealed,
  sameSession,
  saving,
  visibility,
}: EditCloseInput): EditCloseAction {
  if (!open || revealed) return "none";
  if (!sameSession || saving) return "close";
  return visibility === "hidden" ? "closeAndNotifyLater" : "closeAndNotify";
}
