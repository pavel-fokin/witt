import { createElement, memo, type ComponentType, type JSX } from "react";
import ReactMarkdown, { type Components, type ExtraProps } from "react-markdown";
import remarkGfm from "remark-gfm";

type Tag = keyof JSX.IntrinsicElements;

// react-markdown passes the syntax node as a prop; it must not reach the DOM. Checklists and footnotes have classes of their own.
function styled<T extends Tag>(Tag: T, className: string): ComponentType<JSX.IntrinsicElements[T] & ExtraProps> {
  return ({ className: own, node, ...props }) =>
    createElement(Tag, {
      ...props,
      className: own ? `${className} ${own}` : className,
      // Where the block is in the source, for `caretAt`.
      "data-start": node?.position?.start.offset,
      "data-end": node?.position?.end.offset,
    });
}

const nested = "[&_ul]:mt-2 [&_ul]:mb-0 [&_ol]:mt-2 [&_ol]:mb-0";

const Table = styled("table", "border-collapse");

// A heading that opens the note is its title, so it is the largest; each level below steps down.
const components: Components = {
  h1: styled("h1", "mt-10 mb-3 font-serif text-[1.75rem] leading-tight font-semibold first:mb-4 first:text-[2.125rem]"),
  h2: styled("h2", "mt-8 mb-2 font-serif text-[1.4375rem] leading-tight font-semibold"),
  h3: styled("h3", "mt-6 mb-2 text-lg leading-snug font-semibold"),
  h4: styled("h4", "mt-6 mb-2 font-semibold"),
  h5: styled("h5", "mt-6 mb-2 font-semibold"),
  h6: styled("h6", "mt-6 mb-2 font-semibold text-muted"),
  p: styled("p", "mb-4"),
  ul: styled("ul", `mb-4 list-disc pl-6 [&.contains-task-list]:list-none ${nested}`),
  ol: styled("ol", `mb-4 list-decimal pl-6 ${nested}`),
  li: styled("li", "mb-2 marker:text-muted"),
  a: ({ node: _, href, ...props }) => {
    // Other sites open in a new tab, so reading the note is not lost.
    const external = /^https?:\/\//i.test(href ?? "");

    return (
      <a
        href={href}
        className="underline underline-offset-4 hover:text-muted"
        {...(external && { target: "_blank", rel: "noreferrer" })}
        {...props}
      />
    );
  },
  blockquote: styled("blockquote", "mb-4 border-l-2 border-border pl-3 text-muted"),
  code: styled("code", "rounded bg-surface px-1 py-0.5 font-mono text-sm"),
  pre: styled(
    "pre",
    "mb-4 overflow-x-auto rounded-lg bg-surface px-4 py-3 font-mono text-sm [&>code]:rounded-none [&>code]:bg-transparent [&>code]:p-0",
  ),
  hr: styled("hr", "my-8 border-border"),
  img: styled("img", "h-auto max-w-full"),
  // The table scrolls inside its own box, so a wide one never widens the page.
  table: ({ node: _, ...props }) => (
    <div className="mb-4 overflow-x-auto">
      <Table {...props} />
    </div>
  ),
  th: styled("th", "border-b border-border py-2 pr-4 text-left align-top font-semibold text-muted"),
  td: styled("td", "border-b border-border py-2 pr-4 align-top"),
};

/** Renders GitHub-flavoured markdown; raw HTML in the text stays text. */
export const Markdown = memo(function Markdown({ text }: { text: string }) {
  return (
    <div className="min-w-0 leading-7 wrap-break-word [&>:first-child]:mt-0 [&>:last-child]:mb-0">
      <ReactMarkdown remarkPlugins={[remarkGfm]} components={components}>
        {text}
      </ReactMarkdown>
    </div>
  );
});
