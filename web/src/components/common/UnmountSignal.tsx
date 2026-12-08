import { useLayoutEffect } from "react";

/** 随所在内容一同卸载、在卸载时调用回调的空组件，回调需保持引用稳定。 */
export function UnmountSignal({ onUnmount }: { onUnmount: () => void }) {
  useLayoutEffect(() => onUnmount, [onUnmount]);
  return null;
}
