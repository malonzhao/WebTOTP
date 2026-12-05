/** 请求错误中可能携带的响应部分。 */
type ResponseError = { response?: { status?: number; data?: { message?: unknown } } };

/** 返回请求错误的 HTTP 状态码，没有响应时返回 undefined。 */
export function errorStatus(error: unknown): number | undefined {
  return (error as ResponseError | null)?.response?.status;
}

/** 返回服务端在错误响应中给出的消息，没有时返回兜底文案。 */
export function apiErrorMessage(error: unknown, fallback: string): string {
  const message = (error as ResponseError | null)?.response?.data?.message;
  return typeof message === 'string' && message ? message : fallback;
}

/** 返回错误响应中的消息，字符串数组按渲染结果拼接，消息为空或缺失时返回兜底文案。 */
export function responseMessage(error: unknown, fallback: string): string {
  const message = (error as ResponseError | null)?.response?.data?.message;
  if (Array.isArray(message)) {
    return message.join('');
  }
  return typeof message === 'string' && message ? message : fallback;
}
