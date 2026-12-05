/** 头像背景与文字的固定类名调色板，均写成完整字面量以便 Tailwind 扫描保留。 */
export const AVATAR_PALETTE = [
  "bg-primary-700 text-white",
  "bg-emerald-700 text-white",
  "bg-violet-700 text-white",
  "bg-rose-700 text-white",
  "bg-amber-800 text-white",
  "bg-cyan-800 text-white",
  "bg-indigo-700 text-white",
  "bg-teal-700 text-white",
];

/** 名称缺失或为空时使用的中性头像类名。 */
export const AVATAR_NEUTRAL = "bg-gray-500 text-white";

/** 取名称去除首尾空白后的首个字素并转为大写，缺失或为空时返回 "?"。 */
export function avatarInitial(name?: string): string {
  const trimmed = (name ?? "").trim();
  if (!trimmed) return "?";
  const first =
    typeof Intl !== "undefined" && typeof Intl.Segmenter === "function"
      ? new Intl.Segmenter(undefined, { granularity: "grapheme" })
          .segment(trimmed)[Symbol.iterator]()
          .next().value?.segment
      : Array.from(trimmed)[0];
  return (first ?? Array.from(trimmed)[0]).toLocaleUpperCase();
}

/** 按名称的 32 位 FNV-1a 哈希从调色板选取固定类名，缺失或为空时返回中性类名。 */
export function avatarColor(name?: string): string {
  const trimmed = (name ?? "").trim();
  if (!trimmed) return AVATAR_NEUTRAL;
  let hash = 0x811c9dc5;
  for (let i = 0; i < trimmed.length; i++) {
    hash ^= trimmed.charCodeAt(i);
    hash = Math.imul(hash, 0x01000193) >>> 0;
  }
  return AVATAR_PALETTE[hash % AVATAR_PALETTE.length];
}
