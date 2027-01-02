import { useParams, useRouteError } from "react-router";
import { LoadError } from "../components/load-error";
import { PageHeader, PageTitle, column } from "../components/page-header";
import { isNoLongerShared, isNotFound } from "../loaders";
import { NoLongerShared } from "./no-longer-shared";
import { NotFound } from "./not-found";

/** A page that failed to load, inside the layout: the panel stays. */
export function PageError() {
  const error = useRouteError();
  const { id } = useParams();

  if (isNoLongerShared(error)) return <NoLongerShared key={id} id={id!} />;
  if (isNotFound(error)) return <NotFound />;

  return (
    <>
      <PageHeader title="Something went wrong" />
      <div className={`${column} flex flex-col gap-4`}>
        <PageTitle>Something went wrong</PageTitle>
        <LoadError error={error} />
      </div>
    </>
  );
}
