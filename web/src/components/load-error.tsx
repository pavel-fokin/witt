import { Link, useRevalidator } from "react-router";
import { HttpError, isUnavailable } from "../api";
import { Button, buttonClass } from "./ui/button";

/** Says why a page did not load. Asking again helps only if the server did not answer; polling also does it by itself. */
export function LoadError({ error }: { error: unknown }) {
  const revalidator = useRevalidator();
  const refused = error instanceof HttpError && !isUnavailable(error);

  return (
    <div className="flex flex-col items-start gap-4">
      <p className="text-muted">{refused ? error.message : "Cannot reach the server."}</p>
      {refused ? (
        <Link to="/" className={buttonClass("secondary")}>
          Go home
        </Link>
      ) : (
        <Button variant="secondary" disabled={revalidator.state !== "idle"} onClick={() => revalidator.revalidate()}>
          Retry
        </Button>
      )}
    </div>
  );
}
