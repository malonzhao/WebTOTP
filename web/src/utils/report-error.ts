import axios from 'axios';

/** 可安全写入控制台的错误摘要，只含请求方法、路径、状态码与错误类名。 */
export interface ErrorSummary {
  name: string;
  method?: string;
  path?: string;
  status?: number;
}

/** 去掉 URL 的查询串与片段，只保留路径。 */
const pathOf = (url: string | undefined): string | undefined => url?.split(/[?#]/, 1)[0];

/** 从任意错误中提取不含请求体、请求头与凭据的摘要。 */
export function summarizeError(error: unknown): ErrorSummary {
  const declared = (error as { name?: unknown } | null)?.name;
  const name = typeof declared === 'string' ? declared : typeof error;
  const cause = (error as { cause?: unknown } | null)?.cause;
  const request = axios.isAxiosError(error) ? error : axios.isAxiosError(cause) ? cause : null;
  if (!request) {
    return { name };
  }
  return {
    name,
    method: request.config?.method?.toUpperCase(),
    path: pathOf(request.config?.url),
    status: request.response?.status,
  };
}

/** 以操作名和错误摘要向控制台报告错误，绝不输出请求体、请求头、令牌或密码。 */
export function reportError(context: string, error: unknown): void {
  console.error(context, summarizeError(error));
}
