import { useLayoutEffect, useRef, useState } from "react";
import { copyText } from "../copy";
import { moveFocus } from "../focus";
import { Button } from "./ui/button";

/** A text and a button that copies it. The `first` one has the focus. */
export function Copied({ label, text, first }: { label: string; text: string; first?: boolean }) {
  const [copied, setCopied] = useState<boolean>();
  const button = useRef<HTMLButtonElement>(null);

  useLayoutEffect(() => {
    if (first) moveFocus(button.current, false);
  }, [first]);

  return (
    <div>
      <div className="flex justify-between gap-3 text-sm text-muted">
        <p>{label}</p>
        <p role="status">
          {copied === true && "Copied"}
          {copied === false && "Could not copy. Select the text instead."}
        </p>
      </div>
      <div className="mt-1 flex items-center gap-2">
        <code className="min-w-0 flex-1 rounded-md border border-border bg-bg px-3 py-1.5 text-sm wrap-anywhere whitespace-pre-wrap select-all">{text}</code>
        <Button ref={button} variant={first ? "primary" : "secondary"} aria-label={`Copy ${label.toLowerCase()}`} onClick={async () => setCopied(await copyText(text))}>
          Copy
        </Button>
      </div>
    </div>
  );
}
