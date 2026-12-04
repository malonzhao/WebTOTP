/** 单调时钟的当前读数（毫秒），不受设备墙钟调整影响。 */
export const monotonicNow = (): number => performance.now();

/** 墙钟的当前读数（毫秒），设备休眠期间照常前进。 */
export const wallNow = (): number => Date.now();
