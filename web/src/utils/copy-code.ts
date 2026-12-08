/** 把验证码写入剪贴板，失败时抛出错误。 */
export async function copyCode(text: string): Promise<void> {
  if (navigator.clipboard?.writeText) {
    await navigator.clipboard.writeText(text);
    return;
  }
  const area = document.createElement('textarea');
  area.value = text;
  area.setAttribute('readonly', '');
  area.setAttribute('aria-hidden', 'true');
  area.style.position = 'fixed';
  area.style.top = '0';
  area.style.left = '-9999px';
  area.style.opacity = '0';
  document.body.appendChild(area);
  try {
    area.select();
    area.setSelectionRange(0, text.length);
    if (!document.execCommand('copy')) {
      throw new Error('Copy command was rejected');
    }
  } finally {
    area.remove();
  }
}

/** 把仍在获取中的验证码写入剪贴板，安全上下文中借 ClipboardItem 保住用户激活，否则等取到后按 copyCode 写入；取码或写入失败时抛出错误。 */
export async function copyCodeAsync(code: Promise<string>): Promise<void> {
  if (globalThis.isSecureContext && typeof ClipboardItem !== 'undefined' && navigator.clipboard?.write) {
    const blob = code.then(text => new Blob([text], { type: 'text/plain' }));
    await navigator.clipboard.write([new ClipboardItem({ 'text/plain': blob })]);
    return;
  }
  await copyCode(await code);
}
