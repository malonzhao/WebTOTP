/** 可作为焦点去向的元素，只关心它是否仍在文档中。 */
interface Connectable {
  readonly isConnected: boolean;
}

/** 按优先级返回第一个仍在文档中的候选元素，都不在时返回 null。 */
export function pickConnected<T extends Connectable>(
  ...candidates: (T | null | undefined)[]
): T | null {
  return candidates.find((candidate) => candidate?.isConnected) ?? null;
}

/** 对话框打开时默认聚焦的表单字段选择器。 */
export const formFieldSelector = [
  "input:not([disabled]):not([type='hidden'])",
  "select:not([disabled])",
  "textarea:not([disabled])",
].join(",");

/** 对话框没有表单字段时默认聚焦的主操作按钮选择器。 */
export const primaryActionSelector = ".btn-primary:not([disabled])";
