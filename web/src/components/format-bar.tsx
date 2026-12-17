import { useSyncExternalStore } from "react";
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

/** What can be done to the text at the caret. */
export function FormatBar() {
  const here = useSyncExternalStore(watchText, formatsHere).split(" ");

  return (
    // From md up the first name stands right over the edge of the text.
    <div
      role="toolbar"
      aria-label="Format"
      // The text keeps the focus and the selection.
      onMouseDown={(event) => event.preventDefault()}
      className="flex max-md:flex-1 max-md:*:flex-1 md:-ml-3"
    >
      {buttons.map(({ name, label, face, press }) => (
        <Button key={name} variant="ghost" size="icon" aria-pressed={here.includes(name)} aria-label={label} title={label} onClick={press}>
          {face}
        </Button>
      ))}
    </div>
  );
}
