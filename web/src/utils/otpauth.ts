import { EDGE_SPACES } from "./secret";

/** otpauth 链接的解析结果：可导入、不支持的参数组合或无效链接。 */
export type OtpauthResult =
  | { kind: "ok"; secret: string; issuer?: string; account?: string }
  | { kind: "unsupported" }
  | { kind: "invalid" };

/** 解析 otpauth://totp 设置链接，密钥原样返回，由 checkSecret 后续校验。 */
export function parseOtpauth(raw: string): OtpauthResult {
  const text = raw.replace(EDGE_SPACES, "");
  if (!/^otpauth:\/\//i.test(text)) return { kind: "invalid" };
  let url: URL;
  try {
    url = new URL(text);
  } catch {
    return { kind: "invalid" };
  }
  if (url.host.toLowerCase() !== "totp") return { kind: "unsupported" };
  const params = url.searchParams;
  const algorithm = params.get("algorithm");
  const digits = params.get("digits");
  const period = params.get("period");
  if (
    (algorithm !== null && algorithm.toUpperCase() !== "SHA1") ||
    (digits !== null && digits !== "6") ||
    (period !== null && period !== "30")
  )
    return { kind: "unsupported" };
  const secret = params.get("secret");
  if (!secret) return { kind: "invalid" };
  let label: string;
  try {
    label = decodeURIComponent(url.pathname.slice(1));
  } catch {
    return { kind: "invalid" };
  }
  const colon = label.indexOf(":");
  const labelIssuer = colon >= 0 ? label.slice(0, colon).trim() : "";
  const account = (colon >= 0 ? label.slice(colon + 1) : label).trim();
  const issuer = (params.get("issuer") ?? "").trim() || labelIssuer;
  const result: OtpauthResult = { kind: "ok", secret };
  if (issuer) result.issuer = issuer;
  if (account) result.account = account;
  return result;
}
