import { useId, useLayoutEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { NavLink, useLoaderData, useRevalidator } from "react-router";
import { createToken, isConnection, revokeToken, sayWhy, type NewToken, type Token } from "../api";
import { ConnectChatGPT } from "../components/connect-chatgpt";
import { Copied } from "../components/copied";
import { column, PageHeader } from "../components/page-header";
import { PlaceHeading } from "../components/page-heading";
import { Button } from "../components/ui/button";
import { closeDialog, dialogClass, dialogFieldClass } from "../components/ui/dialog";
import { moveFocus } from "../focus";
import { useRoot, type loadTokens } from "../loaders";
import { formatDateTime, formatFullDateTime } from "../time";

/** The settings of what can act on the notes of the person: the tokens that they give to programs, the computers that sync, and the apps that they have connected. */
export function Access() {
  const { tokens, server } = useLoaderData<Awaited<ReturnType<typeof loadTokens>>>();
  const { sharing } = useRoot();
  const revalidator = useRevalidator();
  const newButton = useRef<HTMLButtonElement>(null);
  const newDialog = useRef<HTMLDialogElement>(null);
  const revokeDialog = useRef<HTMLDialogElement>(null);
  // What the open dialog is about. Closed it has nothing, so that the next one starts anew.
  const [naming, setNaming] = useState<"api" | "sync">();
  const [revoking, setRevoking] = useState<Token>();
  const [created, setCreated] = useState<NewToken>();
  const given = tokens.filter((token) => !isConnection(token) && !token.sync);
  const computers = tokens.filter((token) => token.sync);
  const connected = tokens.filter(isConnection);

  // The dialogs open in the same press, or iOS shows no keyboard for the field. They give the focus back to what has it
  // now, which is the button only if told so: Safari does not focus one by a press.
  const askName = (button: HTMLElement, what: "api" | "sync") => {
    moveFocus(button);
    flushSync(() => setNaming(what));
    newDialog.current!.showModal();
  };

  const askToRevoke = (button: HTMLElement, token: Token) => {
    moveFocus(button);
    flushSync(() => setRevoking(token));
    revokeDialog.current!.showModal();
  };

  const onCreated = (token: NewToken) => {
    setCreated(token);
    revalidator.revalidate();
  };

  const onRevoked = (id: string) => {
    // The button that opened the dialog goes with its row.
    moveFocus(newButton.current);
    if (created?.id === id) setCreated(undefined);
    revalidator.revalidate();
  };

  return (
    <>
      <PageHeader title="Settings" heading={<PlaceHeading>Settings</PlaceHeading>} />
      <div className={`${column} flex flex-col gap-5`}>
        <nav aria-label="Settings" className="flex gap-5 border-b border-border">
          <NavLink to="/settings/access" className="-mb-px border-b-2 border-transparent py-2 text-muted hover:text-text aria-[current=page]:border-text aria-[current=page]:text-text pointer-fine:text-sm">
            Access
          </NavLink>
        </nav>
        {created && (
          <Created
            key={created.id}
            token={created}
            onDone={() => {
              setCreated(undefined);
              moveFocus(newButton.current);
            }}
          />
        )}
        <section className="flex flex-col gap-2">
          <div className="flex items-center justify-between gap-3">
            <h2 className="text-lg font-semibold tracking-tight">API tokens</h2>
            {/* A second one would take the place of the first on the page, copied or not. It keeps the focus, so it is not `disabled`. */}
            <Button ref={newButton} variant="primary" aria-disabled={!!created} onClick={(event) => !created && askName(event.currentTarget, "api")}>
              New token
            </Button>
          </div>
          <p className="text-sm text-faint">For programs that you set up with a token, such as Claude Code or Codex. A token opens your notes over MCP and the API, but cannot delete them.</p>
          {given.length === 0 && !server ? (
            <p className="mt-2 text-muted">No tokens yet.</p>
          ) : (
            <ul>
              {given.map((token) => (
                <TokenRow key={token.id} token={token} onRevoke={askToRevoke} />
              ))}
              {server && (
                <li className={tokenRow}>
                  <div className="min-w-0 flex-1">
                    <p>Server token</p>
                    <p className="text-xs text-faint">WITT_API_TOKEN, managed on the server</p>
                  </div>
                </li>
              )}
            </ul>
          )}
        </section>
        {/* Only a hosted server is one to sync with. */}
        {(sharing || computers.length > 0) && (
          <section className="flex flex-col gap-2">
            <div className="flex items-center justify-between gap-3">
              <h2 className="text-lg font-semibold tracking-tight">Computers</h2>
              <Button variant="secondary" aria-disabled={!!created} onClick={(event) => !created && askName(event.currentTarget, "sync")}>
                New computer
              </Button>
            </div>
            <p className="text-sm text-faint">For the witt app and the CLI on a Mac. They keep a copy of all your notes there, and sync it with this server.</p>
            <ul>
              {computers.map((token) => (
                <TokenRow key={token.id} token={token} onRevoke={askToRevoke} />
              ))}
            </ul>
          </section>
        )}
        <ConnectChatGPT />
        {connected.length > 0 && (
          <section className="flex flex-col gap-2">
            <h2 className="text-lg font-semibold tracking-tight">Connected apps</h2>
            <p className="text-sm text-faint">Apps that you allowed on a witt page, such as ChatGPT. They use MCP and have no token to copy, and cannot delete notes.</p>
            <ul>
              {connected.map((token) => (
                <TokenRow key={token.id} token={token} onRevoke={askToRevoke} />
              ))}
            </ul>
          </section>
        )}
      </div>
      <dialog ref={newDialog} aria-label={naming === "sync" ? "New computer" : "New token"} onClose={() => setNaming(undefined)} className={dialogClass}>
        {naming && <NameForm sync={naming === "sync"} onCreated={onCreated} />}
      </dialog>
      <dialog ref={revokeDialog} aria-label={revoking && isConnection(revoking) ? "Revoke access" : "Revoke token"} onClose={() => setRevoking(undefined)} className={dialogClass}>
        {revoking && <Revoke token={revoking} onRevoked={onRevoked} />}
      </dialog>
    </>
  );
}

const tokenRow = "flex items-center gap-3 border-b border-border py-2 last:border-0";

function TokenRow({ token, onRevoke }: { token: Token; onRevoke: (button: HTMLElement, token: Token) => void }) {
  const { createdAt, usedAt, expiresAt } = token;
  // With what tells two of a name apart.
  const label = isConnection(token) ? `${titleOf(token)}, connected ${formatDateTime(createdAt)}` : `${titleOf(token)} …${token.hint}`;
  return (
    <li className={tokenRow}>
      <div className="min-w-0 flex-1">
        <p className="wrap-anywhere">
          {titleOf(token)}
          <Hint of={token} />
        </p>
        <p className="text-xs text-faint">
          {isConnection(token) ? "Connected" : "Created"} {formatDateTime(createdAt)} · {usedAt ? `Last used ${formatDateTime(usedAt)}` : "Never used"}
          {expiresAt && ` · Access until ${formatFullDateTime(expiresAt)}`}
        </p>
      </div>
      <Button variant="secondary" aria-label={`Revoke ${label}`} onClick={(event) => onRevoke(event.currentTarget, token)}>
        Revoke
      </Button>
    </li>
  );
}

/** An app is called as people know it. In the history it has the name of its token. */
const titleOf = (token: Token) => (isConnection(token) && token.name === "chatgpt" ? "ChatGPT" : token.name);

/** How the token ends, which tells two with the same name apart. The person has not seen the token of an app. */
const Hint = ({ of: token }: { of: Token }) => !isConnection(token) && <span className="font-mono text-sm text-faint"> …{token.hint}</span>;

/** The token itself, which is shown only here and only now. It is no dialog, so that nothing but its button closes it. */
function Created({ token: { name, token, sync }, onDone }: { token: NewToken; onDone: () => void }) {
  return (
    <section aria-label={`Token ${name} created`} className="flex flex-col gap-3 rounded-lg border border-accent p-4">
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <h2 className="font-semibold wrap-anywhere">Token “{name}” created</h2>
          <p className="text-sm text-muted">Copy it now. It is shown only once.</p>
        </div>
        <Button variant="secondary" onClick={onDone}>
          Done
        </Button>
      </div>
      {sync ? (
        <>
          <Copied label="Contents of ~/.witt/remote" text={`url = ${location.origin}\ntoken = ${token}`} first />
          <p className="text-sm text-muted">Put them in that file on the computer. Nobody else may open it, or witt does not sync:</p>
          <Copied label="Command" text="chmod 600 ~/.witt/remote" />
        </>
      ) : (
        <>
          <Copied label="Token" text={token} first />
          <Copied label="MCP address" text={`${location.origin}/mcp`} />
          <Copied label="Server address" text={location.origin} />
        </>
      )}
    </section>
  );
}

function NameForm({ sync, onCreated }: { sync: boolean; onCreated: (token: NewToken) => void }) {
  const hintId = useId();
  const errorId = useId();
  const input = useRef<HTMLInputElement>(null);
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();

  // `showModal()` focuses the element with the attribute. React's `autoFocus` sets none.
  useLayoutEffect(() => input.current!.setAttribute("autofocus", ""), []);

  const create = async (event: React.FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setError(undefined);

    try {
      const token = await createToken(name.trim(), sync);
      // The form is gone if the person has cancelled, maybe for another dialog, which then stays. Closed first: what is
      // behind an open dialog takes no focus.
      input.current?.closest("dialog")!.close();
      onCreated(token);
    } catch (failure) {
      setError(sayWhy(failure, "If the token is in the list all the same, revoke it and try again."));
      setBusy(false);
    }
  };

  return (
    <form onSubmit={create}>
      <h1 className="text-lg font-semibold">{sync ? "New computer" : "New token"}</h1>
      <input
        ref={input}
        type="text"
        aria-label="Name"
        aria-invalid={!!error}
        aria-describedby={`${hintId} ${errorId}`}
        placeholder={sync ? "Name, such as macbook" : "Name, such as claude"}
        autoComplete="off"
        autoCapitalize="none"
        spellCheck={false}
        maxLength={64}
        value={name}
        onChange={(event) => {
          setName(event.target.value);
          setError(undefined);
        }}
        className={`${dialogFieldClass} mt-3`}
      />
      <p id={hintId} className="mt-2 text-sm text-muted">
        Lowercase letters, digits and hyphens.{!sync && " Shown in note history."}
      </p>
      <p id={errorId} role="alert" className="mt-2 min-h-5 text-sm text-accent">
        {error}
      </p>
      <div className="mt-3 flex justify-end gap-2">
        <Button variant="secondary" onClick={closeDialog}>
          Cancel
        </Button>
        <Button variant="primary" type="submit" disabled={busy || name.trim() === ""}>
          Create
        </Button>
      </div>
    </form>
  );
}

function Revoke({ token, onRevoked }: { token: Token; onRevoked: (id: string) => void }) {
  const heading = useRef<HTMLHeadingElement>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();

  const revoke = async () => {
    setBusy(true);
    setError(undefined);

    try {
      await revokeToken(token.id);
      // As in the form for a new one.
      heading.current?.closest("dialog")!.close();
      onRevoked(token.id);
    } catch (failure) {
      setError(sayWhy(failure, isConnection(token) ? "The app may still have access." : "The token may still work."));
      setBusy(false);
    }
  };

  return (
    <>
      <h1 ref={heading} className="text-lg font-semibold wrap-anywhere">
        Revoke “{titleOf(token)}”
        <Hint of={token} />?
      </h1>
      <p className="mt-2 text-sm text-muted">
        {token.sync
          ? "The computer stops syncing right away. The notes that it has stay on it."
          : `${isConnection(token) ? `Connected ${formatDateTime(token.createdAt)}. The app loses` : "Apps that use this token lose"} access right away. Notes stay, and their history keeps the name.`}
      </p>
      <p role="alert" className="mt-2 min-h-5 text-sm text-accent">
        {error}
      </p>
      <div className="mt-3 flex justify-end gap-2">
        {/* The safe choice is the first, so it has the focus. */}
        <Button variant="secondary" onClick={closeDialog}>
          Cancel
        </Button>
        <Button variant="primary" disabled={busy} onClick={revoke}>
          Revoke
        </Button>
      </div>
    </>
  );
}
