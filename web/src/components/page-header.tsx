import { Link } from "react-router";
import { useDesktop } from "../hooks/use-desktop";
import { chevron, Icon } from "./icon";
import { buttonClass } from "./ui/button";

type Props = {
  /** Only names the tab. */
  title: string;
  /** On the left: the way back, or what the home page shows in its place. */
  back?: React.ReactNode;
  actions?: React.ReactNode;
  /** What can be done to the text. Over the text from md up, and as wide as the header lets it below. */
  tools?: React.ReactNode;
  /** The find bar. While there is one, it takes the whole header. */
  find?: React.ReactNode;
};

/** The bar at the top of every page, with what can be done to the page. */
export function PageHeader({ title, back = <BackToNotes />, actions, tools, find }: Props) {
  // With tools there are eight controls, too many for 44px each on a phone: the format buttons give way (see FormatBar),
  // and back and Done keep their size. At 320px the padding and the gaps do too.
  const narrowToolSpacing = tools ? "max-[21rem]:pointer-coarse:gap-0.5 max-[21rem]:pointer-coarse:px-1" : "";

  return (
    <header className={`sticky top-(--seen-top) z-10 flex h-15 items-center bg-bg window-buttons:max-md:pl-20 ${find ? "" : `gap-1 px-2 md:px-6 ${narrowToolSpacing}`}`}>
      <title>{`${title} · witt`}</title>
      {find || (
        <>
          {back}
          {tools && <div className="mx-auto flex w-full max-w-[40rem] items-center gap-1 max-[21rem]:pointer-coarse:gap-0.5">{tools}</div>}
          {actions && <div className="ml-auto flex items-center gap-1">{actions}</div>}
        </>
      )}
    </header>
  );
}

/** `short` leaves only the arrow to see. */
export function Back({ to, label, short }: { to: string; label: string; short?: boolean }) {
  return (
    <Link to={to} className={buttonClass("ghost", short ? "icon" : "default")}>
      <Icon d={chevron} className="size-4 rotate-180" />
      <span className={short ? "sr-only" : undefined}>{label}</span>
    </Link>
  );
}

/** The way to the notes below md, where there is no column of them. */
export function BackToNotes({ short }: { short?: boolean }) {
  return useDesktop() ? null : <Back to="/" label="Notes" short={short} />;
}

/** The column of a page's content: 640px of text from md up, centred in what the sidebar leaves. On the left is always place for the markers of changes. */
export const column = "mx-auto w-full max-w-[43rem] pt-3 pr-4 pb-16 pl-6 md:pr-6";

/** The heading of a page that shows no note. */
export function PageTitle({ children }: { children: React.ReactNode }) {
  return <h1 className="text-2xl font-semibold tracking-tight">{children}</h1>;
}
