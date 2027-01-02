import { useEffect, useId, useLayoutEffect, useRef, useState } from "react";
import { useNavigate, useRevalidator } from "react-router";
import { getWhoHas, invite, inviteByLink, leaveNote, removeMember, sayWhy, stopSharing, uninvite, type Invitation, type Note, type WhoHas } from "../api";
import { moveFocus } from "../focus";
import { useRequest } from "../hooks/use-request";
import { useRoot } from "../loaders";
import { namesOf } from "../sharing";
import { formatFullDateTime } from "../time";
import { Copied } from "./copied";
import { useListAddress } from "./tag-filter";
import { Button } from "./ui/button";
import { closeDialog, dialogClass, dialogFieldClass } from "./ui/dialog";

type Props = {
  note: Note;
  open: boolean;
  onClose: () => void;
  /** The note has gone from the person. */
  onLeft: () => void;
  ref: React.RefObject<HTMLDialogElement | null>;
};

/** Who has a note, and what the person can do about it. It is opened with `showModal()`, and starts anew each time. */
export function SharingDialog({ note, open, onClose, onLeft, ref }: Props) {
  const titleId = useId();

  return (
    <dialog ref={ref} aria-labelledby={titleId} onClose={onClose} className={dialogClass}>
      {open && (note.sharedBy ? <Shared note={note} titleId={titleId} onLeft={onLeft} /> : <Sharing note={note} titleId={titleId} />)}
    </dialog>
  );
}

/** Where the person cannot change it: the witt of a computer knows only what its server tells. */
const Elsewhere = () => <p className="mt-3 text-sm text-muted">To change who has this note, open witt on your server in a browser.</p>;

/** For the owner: who has the note, who is invited, and a way to invite more. */
function Sharing({ note, titleId }: { note: Note; titleId: string }) {
  const { sharing } = useRoot();
  const revalidator = useRevalidator();
  const heading = useRef<HTMLHeadingElement>(null);
  const input = useRef<HTMLInputElement>(null);
  const [who, setWho] = useState<WhoHas>();
  const [username, setUsername] = useState("");
  const [link, setLink] = useState<Invitation & { link: string }>();
  const { busy, error, setError, send } = useRequest();

  // `showModal()` focuses the element with the attribute. React's `autoFocus` sets none.
  useLayoutEffect(() => input.current?.setAttribute("autofocus", ""), []);

  // Again with every poll: the one who is invited can answer meanwhile.
  useEffect(() => {
    const request = new AbortController();
    getWhoHas(note.id, request.signal).then(setWho, (failure) => !request.signal.aborted && setError(sayWhy(failure, "")));
    return () => request.abort();
  }, [note]);

  const act = (change: () => Promise<unknown>) =>
    send(async () => {
      await change();
      setWho(await getWhoHas(note.id));
      revalidator.revalidate();
    }, "See below who has the note now.");

  /** The button that was pressed goes, and the focus with it. */
  const takeBack = async (change: () => Promise<unknown>) => {
    if (await act(change)) moveFocus(heading.current);
  };

  const inviteByName = async (event: React.FormEvent) => {
    event.preventDefault();
    if (await act(() => invite(note.id, username.trim()))) setUsername("");
  };

  const members = who?.members ?? [];
  const invitations = who?.invitations ?? [];
  // Once used or taken back it is no longer there to copy.
  const made = link && invitations.some(({ id }) => id === link.id) ? link : undefined;

  return (
    <>
      <h1 ref={heading} id={titleId} tabIndex={-1} className="text-lg font-semibold">
        Share this note
      </h1>
      {sharing ? (
        <>
          <p className="mt-2 text-sm text-muted">
            The people you invite see the note with its whole history, also what you have deleted from the text. They can change it, and so can their agents. Only you can delete it.
          </p>
          <form onSubmit={inviteByName} className="mt-4 flex gap-2">
            <input
              ref={input}
              type="text"
              aria-label="Username"
              placeholder="Username"
              autoComplete="off"
              autoCapitalize="none"
              spellCheck={false}
              value={username}
              onChange={(event) => {
                setUsername(event.target.value);
                setError(undefined);
              }}
              className={`${dialogFieldClass} min-w-0 flex-1`}
            />
            <Button variant="primary" type="submit" disabled={busy || username.trim() === ""}>
              Invite
            </Button>
          </form>
        </>
      ) : (
        <Elsewhere />
      )}
      <p role="alert" className="mt-2 min-h-5 text-sm text-accent">
        {error}
      </p>
      {(members.length > 0 || invitations.length > 0) && (
        <ul aria-label="Who has the note" className="mt-1">
          {members.map(({ id, username }) => (
            <Row key={id} name={username} about="Reads and changes the note">
              {sharing && (
                <Button variant="secondary" disabled={busy} aria-label={`Remove ${username}`} onClick={() => takeBack(() => removeMember(note.id, id))}>
                  Remove
                </Button>
              )}
            </Row>
          ))}
          {invitations.map(({ id, username, expiresAt }) => (
            <Row key={id} name={username ?? "Link for one person"} about={expiresAt ? `Not used yet. Works until ${formatFullDateTime(expiresAt)}` : "Invited, no answer yet"}>
              <Button variant="secondary" disabled={busy} aria-label={username ? `Cancel the invitation of ${username}` : "Cancel the link"} onClick={() => takeBack(() => uninvite(note.id, id))}>
                Cancel
              </Button>
            </Row>
          ))}
        </ul>
      )}
      {made && (
        <div className="mt-3">
          <Copied label="Link" text={`${location.origin}${made.link}`} first />
          <p className="mt-2 text-sm text-muted">Send it to one person. The first who accepts gets the note. The link is shown only now.</p>
        </div>
      )}
      <div className="mt-4 flex flex-wrap justify-end gap-2">
        {sharing && !made && (
          <Button variant="secondary" disabled={busy} onClick={() => act(async () => setLink(await inviteByLink(note.id)))}>
            Make a link
          </Button>
        )}
        {sharing && members.length > 0 && (
          <Button variant="secondary" disabled={busy} onClick={() => takeBack(() => stopSharing(note.id))}>
            Stop sharing
          </Button>
        )}
        <Button variant="secondary" onClick={closeDialog}>
          Done
        </Button>
      </div>
    </>
  );
}

const Row = ({ name, about, children }: { name: string; about: string; children: React.ReactNode }) => (
  <li className="flex items-center gap-3 border-b border-border py-2 last:border-0">
    <div className="min-w-0 flex-1">
      <p className="wrap-anywhere">{name}</p>
      <p className="text-xs text-faint">{about}</p>
    </div>
    {children}
  </li>
);

/** For another person who has the note: whose it is, and a way to give it up. */
function Shared({ note: { id, sharedBy, sharedWith }, titleId, onLeft }: { note: Note; titleId: string; onLeft: () => void }) {
  const { sharing } = useRoot();
  const navigate = useNavigate();
  const list = useListAddress();
  const heading = useRef<HTMLHeadingElement>(null);
  const { busy, error, send } = useRequest();

  const leave = (copy: boolean) =>
    send(async () => {
      const kept = await leaveNote(id, copy);
      onLeft();
      heading.current?.closest("dialog")!.close();
      await navigate(kept ? `/notes/${kept.id}` : list);
    }, "You still have the note.");

  return (
    <>
      <h1 ref={heading} id={titleId} className="text-lg font-semibold wrap-anywhere">
        {sharedBy} shares this note with you
      </h1>
      <p className="mt-2 text-sm text-muted">
        {sharedWith && `It is also shared with ${namesOf(sharedWith)}. `}
        You can read and change it, and so can your agents. Only {sharedBy} can delete it or invite others.
      </p>
      {sharing ? <p className="mt-2 text-sm text-muted">If you leave, it goes from your notes. A copy is yours alone, and starts without the history.</p> : <Elsewhere />}
      <p role="alert" className="mt-2 min-h-5 text-sm text-accent">
        {error}
      </p>
      <div className="mt-3 flex flex-wrap justify-end gap-2">
        {/* The safe choice is the first, so it has the focus. */}
        <Button variant="secondary" onClick={closeDialog}>
          {sharing ? "Cancel" : "Done"}
        </Button>
        {sharing && (
          <>
            <Button variant="secondary" disabled={busy} onClick={() => leave(true)}>
              Keep a copy and leave
            </Button>
            <Button variant="primary" disabled={busy} onClick={() => leave(false)}>
              Leave
            </Button>
          </>
        )}
      </div>
    </>
  );
}
