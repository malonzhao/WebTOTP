import { useState } from "react";
import { Transition } from "@headlessui/react";

/** 固定在页面底部的非交互提示气泡，消息为空时淡出。 */
export function Toast({ message }: { message: string }) {
  const [shown, setShown] = useState(message);
  if (message && message !== shown) setShown(message);

  return (
    <div
      role="status"
      aria-live="polite"
      className="pointer-events-none fixed bottom-4 left-4 right-24 z-40 sm:inset-x-0 sm:bottom-6 sm:mx-auto sm:w-fit sm:max-w-md"
    >
      <Transition show={Boolean(message)}>
        <div className="break-words rounded-lg bg-gray-900 px-4 py-3 text-sm text-white shadow-lg transition duration-200 ease-out data-[closed]:opacity-0 data-[leave]:duration-100 data-[leave]:ease-in dark:bg-gray-100 dark:text-gray-900">
          {shown}
        </div>
      </Transition>
    </div>
  );
}
