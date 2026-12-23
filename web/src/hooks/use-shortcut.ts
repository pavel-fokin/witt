import { useEffect, useEffectEvent } from "react";

export const isMac = /Mac|iPhone|iPad/.test(navigator.platform);

/**
 * Runs `action` when ⌘ (Ctrl elsewhere) and the key, a letter or a code such as "Backslash", are pressed anywhere on the
 * page, even in a field. The key is matched by its place on the keyboard, so it works in any layout. While `active` says no, the keys are left alone.
 */
export function useShortcut(key: string, action: () => void, active: () => boolean = () => true) {
  const run = useEffectEvent(action);
  const isActive = useEffectEvent(active);

  useEffect(() => {
    const code = key.length === 1 ? `Key${key.toUpperCase()}` : key;

    const onKey = (e: KeyboardEvent) => {
      const meta = isMac ? e.metaKey : e.ctrlKey;
      const other = isMac ? e.ctrlKey : e.metaKey;
      if (e.code !== code || !meta || other || e.shiftKey || e.altKey || e.repeat || e.isComposing || !isActive()) return;

      // Always: otherwise the browser does its own thing, such as asking where to save the page.
      e.preventDefault();
      run();
    };

    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [key]);
}
