import assert from "node:assert/strict";
import { task } from "./ax.ts";

// "10 ГБ" is in two lines of the note.
task("change one line of a long note", ({ before, notes, ask }) => {
  ask("В архитектуре Полки исправь ограничение на размер базы: не 10, а 20 ГБ.");
  const line = "- Размер базы: не больше 10 ГБ.";
  assert.ok(before.architecture.includes(line));
  assert.deepEqual(notes(), { ...before, architecture: before.architecture.replace(line, line.replace("10", "20")) });
});
