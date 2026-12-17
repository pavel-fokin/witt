import { useEffect, useState } from "react";

/** Copies text to the clipboard; `copied` is true for 2 seconds after. */
export function useCopy() {
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    if (!copied) return;
    const timer = setTimeout(() => setCopied(false), 2000);
    return () => clearTimeout(timer);
  }, [copied]);

  const copy = async (text: string) => setCopied(await copyText(text));

  return { copied, copy };
}

// The clipboard API needs a secure context, which a phone on the LAN's http:// address lacks;
// there the older copy command still works, as long as it runs inside the tap.
export async function copyText(text: string) {
  try {
    if (!window.isSecureContext) return copyByCommand(text);

    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    return false;
  }
}

function copyByCommand(text: string) {
  const area = document.createElement("textarea");
  area.value = text;
  area.readOnly = true;
  area.style.position = "fixed";
  area.style.opacity = "0";
  const pressed = document.activeElement as HTMLElement | null;
  document.body.append(area);

  try {
    area.select();
    area.setSelectionRange(0, text.length);
    return document.execCommand("copy");
  } finally {
    area.remove();
    pressed?.focus({ preventScroll: true });
  }
}
