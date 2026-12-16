import { useRouteError } from "react-router";
import { LoadError } from "../components/load-error";
import { PageHeader, PageTitle, column } from "../components/page-header";
import { SearchButton } from "../components/search";
import { isNotFound } from "../loaders";
import { NotFound } from "./not-found";

/** A page that failed to load, inside the layout: the sidebar stays. */
export function PageError() {
  const error = useRouteError();

  if (isNotFound(error)) return <NotFound />;

  return (
    <>
      <PageHeader title="Something went wrong" actions={<SearchButton />} />
      <div className={`${column} flex flex-col gap-4`}>
        <PageTitle>Something went wrong</PageTitle>
        <LoadError error={error} />
      </div>
    </>
  );
}
