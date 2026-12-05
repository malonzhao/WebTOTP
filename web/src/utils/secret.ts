/** 密钥校验失败的类型，与服务端 totp.NormalizeSecret 的错误一一对应。 */
export type SecretError = "uri" | "alphabet" | "length";

/** 规范化后的密钥及其校验结果，error 为 null 表示可提交。 */
export interface SecretCheck {
  secret: string;
  error: SecretError | null;
}

/** 规范化后密钥允许的最短长度。 */
export const SECRET_MIN_LENGTH = 16;

/** 规范化后密钥允许的最长长度。 */
export const SECRET_MAX_LENGTH = 256;

/** 与 Go unicode.IsSpace 一致的空白字符类。 */
const SPACE = String.raw`\t\n\v\f\r \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000`;

/** 规范化时移除的空白字符与连字符。 */
const SEPARATORS = new RegExp(`[${SPACE}-]`, "g");

/** 首尾空白，用于在判断 otpauth:// 前修剪原始值。 */
export const EDGE_SPACES = new RegExp(`^[${SPACE}]+|[${SPACE}]+$`, "g");

/** 按服务端规则规范化并校验用户输入的 Base32 密钥。 */
export function checkSecret(raw: string): SecretCheck {
  const secret = raw
    .replace(SEPARATORS, "")
    .replace(/[a-z]/g, (letter) =>
      String.fromCharCode(letter.charCodeAt(0) - 32),
    )
    .replace(/=+$/, "");
  if (/^otpauth:\/\//i.test(raw.replace(EDGE_SPACES, "")))
    return { secret, error: "uri" };
  if (!/^[A-Z2-7]*$/.test(secret)) return { secret, error: "alphabet" };
  if (secret.length < SECRET_MIN_LENGTH || secret.length > SECRET_MAX_LENGTH)
    return { secret, error: "length" };
  return { secret, error: null };
}
