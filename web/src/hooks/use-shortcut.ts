import { useEffect, useEffectEvent } from "react";

const mod = /Mac|iPhone|iPad/.test(navigator.platform) ? "Meta" : "Control";

/**
 * Runs `action` when ⌘ (Ctrl elsewhere) and the letter are pressed anywhere on the page, even in a field.
 * The key is matched by its place on the keyboard, so it works in any layout.
 */
export function useShortcut(letter: string, action: () => void) {
  const run = useEffectEvent(action);

  useEffect(() => {
    const code = `Key${letter.toUpperCase()}`;

    const onKey = (e: KeyboardEvent) => {
      const meta = mod === "Meta" ? e.metaKey : e.ctrlKey;
      const other = mod === "Meta" ? e.ctrlKey : e.metaKey;
      if (e.code !== code || !meta || other || e.shiftKey || e.altKey || e.repeat || e.isComposing) return;

      // Always: otherwise the browser asks where to save the page.
      e.preventDefault();
      run();
    };

    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [letter]);
}
