import { useNavigate, useRevalidator } from "react-router";
import { acceptInvitation, declineInvitation, type Waiting } from "../api";
import { useRequest } from "../hooks/use-request";
import { useRoot } from "../loaders";
import { focusHeading } from "./page-heading";
import { Button } from "./ui/button";

/** The notes that others want to share with the person, each until it is accepted or declined. */
export function Invitations() {
  const { invitations } = useRoot();
  if (invitations.length === 0) return null;

  return (
    <ul aria-label="Invitations" className="mb-5 flex flex-col gap-2 px-3">
      {invitations.map((invitation) => (
        <li key={invitation.id}>
          <Asked invitation={invitation} />
        </li>
      ))}
    </ul>
  );
}

function Asked({ invitation: { id, from, title } }: { invitation: Waiting }) {
  const navigate = useNavigate();
  const revalidator = useRevalidator();
  const { busy, error, send } = useRequest();
  const still = "The invitation is still here.";

  const accept = () => send(async () => navigate(`/notes/${(await acceptInvitation(id)).id}`), still);
  const decline = () =>
    send(async () => {
      await declineInvitation(id);
      await revalidator.revalidate();
      // The button goes with the invitation.
      focusHeading();
    }, still);

  return (
    <section aria-label={`Invitation from ${from}`} className="flex flex-col gap-3 rounded-lg border border-border p-4">
      <div>
        <p className="wrap-anywhere">
          <span className="font-semibold">{from}</span> shares “{title}” with you
        </p>
        <p className="mt-1 text-sm text-muted">You will both read and change the same note, and so will the agents that each of you connects to witt.</p>
        {error && (
          <p role="alert" className="mt-2 text-sm text-accent">
            {error}
          </p>
        )}
      </div>
      <div className="flex gap-2">
        <Button variant="primary" disabled={busy} onClick={accept}>
          Accept
        </Button>
        <Button variant="secondary" disabled={busy} onClick={decline}>
          Decline
        </Button>
      </div>
    </section>
  );
}
