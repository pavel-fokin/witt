import { useEffect, useRef, useSyncExternalStore } from "react";
import { format, formatsHere, watchText } from "../rich-text";
import { code, Icon, list } from "./icon";
import { Button } from "./ui/button";

const buttons = [
  { name: "heading2", label: "Heading", face: "H2", press: () => format.heading(2) },
  { name: "heading3", label: "Subheading", face: "H3", press: () => format.heading(3) },
  { name: "list", label: "List", face: <Icon d={list} />, press: format.list },
  { name: "bold", label: "Bold", face: <b>B</b>, press: format.bold },
  { name: "code", label: "Code", face: <Icon d={code} />, press: format.code },
];

/** What can be done to the text at the caret. In the header with a mouse, right above the keyboard on a phone. */
export function FormatBar() {
  const bar = useRef<HTMLDivElement>(null);
  const here = useSyncExternalStore(watchText, formatsHere).split(" ");

  // iOS lays the keyboard over the page, so the bottom of the window is under it.
  useEffect(() => {
    const seen = window.visualViewport!;
    const place = () => bar.current!.style.setProperty("--keyboard", `${Math.max(0, window.innerHeight - seen.height - seen.offsetTop)}px`);
    place();
    seen.addEventListener("resize", place);
    seen.addEventListener("scroll", place);

    return () => {
      seen.removeEventListener("resize", place);
      seen.removeEventListener("scroll", place);
    };
  }, []);

  return (
    <div
      ref={bar}
      role="toolbar"
      aria-label="Format"
      // The text keeps the focus and the selection, and a phone its keyboard.
      onMouseDown={(event) => event.preventDefault()}
      className="flex pointer-coarse:fixed pointer-coarse:inset-x-0 pointer-coarse:bottom-(--keyboard) pointer-coarse:border-t pointer-coarse:border-border pointer-coarse:bg-bg pointer-coarse:*:flex-1"
    >
      {buttons.map(({ name, label, face, press }) => (
        <Button key={name} variant="ghost" aria-pressed={here.includes(name)} aria-label={label} title={label} onClick={press}>
          {face}
        </Button>
      ))}
    </div>
  );
}
