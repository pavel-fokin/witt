import { Link } from "react-router";
import { PageHeader, PageTitle, column } from "../components/page-header";
import { SearchButton } from "../components/search";
import { buttonClass } from "../components/ui/button";

export function NotFound() {
  return (
    <>
      <PageHeader title="Not found" actions={<SearchButton />} />
      <div className={`${column} flex flex-col items-start gap-4`}>
        <PageTitle>Not found</PageTitle>
        <p className="text-muted">There is nothing at this address.</p>
        <Link to="/" className={buttonClass("secondary")}>
          Go home
        </Link>
      </div>
    </>
  );
}
