import { useRevalidator } from "react-router";
import { Button } from "./ui/button";

/** The message for a server that does not answer, and a button to ask again. Polling also tries again by itself. */
export function Unreachable() {
  const revalidator = useRevalidator();

  return (
    <div className="flex flex-col items-start gap-4">
      <p className="text-muted">Cannot reach the server.</p>
      <Button variant="secondary" disabled={revalidator.state !== "idle"} onClick={() => revalidator.revalidate()}>
        Retry
      </Button>
    </div>
  );
}
