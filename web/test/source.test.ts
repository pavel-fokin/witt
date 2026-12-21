/** Checks what is kept of the markdown of a note when it is changed in a textarea. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { shownSource, spliceSource } from "../src/source.ts";

const mixed = "one\r\ntwo\nthree\rfour\r\n";

test("a change keeps the line endings around it", () => {
  assert.equal(spliceSource(mixed, shownSource(mixed)), mixed);
  assert.equal(spliceSource(mixed, "one\ntwo!\nthree\nfour\n"), "one\r\ntwo!\nthree\rfour\r\n");
  assert.equal(spliceSource(mixed, "one\ntwo\nfour\n"), "one\r\ntwo\nfour\r\n");
});

test("new lines end as those of the note", () => {
  assert.equal(spliceSource(mixed, "one\ntwo\nnew\nthree\nfour\n"), "one\r\ntwo\nnew\r\nthree\rfour\r\n");
  assert.equal(spliceSource("a\nb", "a\nx\nb"), "a\nx\nb");
  assert.equal(spliceSource("", "a\nb"), "a\nb");
});

/** All the texts of up to four of these. */
const texts = (parts: string[]) => {
  let all = [""];
  for (let length = 0; length < 4; length++) all = [...new Set(["", ...all.flatMap((text) => parts.map((part) => text + part))])];
  return all;
};

test("no line break is lost or made, with any endings", () => {
  assert.equal(shownSource(spliceSource("a\rb", "a\n\nb")), "a\n\nb");

  for (const original of texts(["a", "b", "\r", "\n", "\r\n"])) {
    for (const value of texts(["a", "b", "\n"])) {
      assert.equal(shownSource(spliceSource(original, value)), value, JSON.stringify([original, value]));
    }
  }
});
