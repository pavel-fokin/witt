import { useRouteError } from "react-router";
import { PageHeader, column } from "../components/page-header";
import { Unreachable } from "../components/unreachable";
import { HttpError, isUnavailable } from "../api";
import { isNotFound } from "../loaders";
import { NotFound } from "./not-found";

/** A page that failed to load, inside the layout: the sidebar stays. */
export function PageError() {
  const error = useRouteError();

  if (isNotFound(error)) return <NotFound />;

  return (
    <>
      <PageHeader title="Something went wrong" />
      <div className={column}>
        {error instanceof HttpError && !isUnavailable(error) ? <p className="text-muted">{error.message}</p> : <Unreachable />}
      </div>
    </>
  );
}
