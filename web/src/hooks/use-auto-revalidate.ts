import { useEffect, useEffectEvent } from "react";
import { useFetchers, useNavigation, useRevalidator } from "react-router";

/** A tick waits while anything loads or saves, so a poll never overlaps a save. */
export function useAutoRevalidate(ms: number) {
  const revalidator = useRevalidator();
  const navigation = useNavigation();
  const fetchers = useFetchers();
  const busy = revalidator.state !== "idle" || navigation.state !== "idle" || fetchers.some((fetcher) => fetcher.state !== "idle");

  const tick = useEffectEvent(() => {
    if (!busy && document.visibilityState === "visible") revalidator.revalidate();
  });

  useEffect(() => {
    const id = setInterval(tick, ms);
    document.addEventListener("visibilitychange", tick);

    return () => {
      clearInterval(id);
      document.removeEventListener("visibilitychange", tick);
    };
  }, [ms]);
}
