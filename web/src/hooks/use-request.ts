import { useState } from "react";
import { sayWhy } from "../api";

/** A request that a button sends: whether it is on its way, and why it failed. The button is `disabled` while `busy`. */
export function useRequest() {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();

  /** Runs the whole of it, with a move to another page, and gives whether it went well. `so` is what a server out of reach means. */
  const send = async (run: () => Promise<unknown>, so: string) => {
    setBusy(true);
    setError(undefined);

    try {
      await run();
      return true;
    } catch (failure) {
      setError(sayWhy(failure, so));
      return false;
    } finally {
      setBusy(false);
    }
  };

  return { busy, error, setError, send };
}
