import { useEffect, useState } from "react";
import { useRoot } from "../loaders";

/** Only hosted witt publishes an MCP address for OAuth. A local server can also be behind HTTPS. */
export function ConnectChatGPT() {
  const { signOut } = useRoot();
  const [address, setAddress] = useState<string>();

  useEffect(() => {
    if (!signOut || location.protocol !== "https:") return;

    const controller = new AbortController();
    fetch("/.well-known/oauth-protected-resource/mcp", { signal: controller.signal })
      .then((response) => response.ok && response.json())
      .then((metadata) => {
        if (typeof metadata?.resource === "string") setAddress(metadata.resource);
      })
      .catch(() => {}); // The notes and settings still work without the instructions.
    return () => controller.abort();
  }, [signOut]);

  if (!address) return null;

  return (
    <details className="text-sm text-muted">
      <summary className="cursor-pointer font-medium text-text">Connect ChatGPT</summary>
      <ol className="mt-2 list-decimal space-y-1 pl-5">
        <li>In ChatGPT on the web, add <code className="wrap-anywhere select-all">{address}</code> as a custom MCP server.</li>
        <li>When ChatGPT opens witt, press Allow.</li>
        <li>Tell it “Save this to witt with the tag #idea.”</li>
      </ol>
    </details>
  );
}
