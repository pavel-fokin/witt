/** Checks in Chrome that an edit keeps the formulas of a note as they are written. */
import assert from "node:assert/strict";
import { test } from "node:test";
import { contentOf, create, done, edit, page, press, select, text, type } from "./helpers.ts";

const formulas = {
  "in a line": "The set $\\{a,\\, b_i\\}$ and $a_1 * b_2 * c$ end",
  "between two dollars": "The set $$\\{a,\\, b_i\\}$$ end",
  "over two lines": "Take $x\\_y$ and $\\{a,\n\\, b\\}$ end",
  "at the start of a line": "$\\{a\\}$ is a set\n$\\|v\\|$ end",
  "with stars around them": "Take **$\\{a\\}$** and *so $\\_b$* end",
  "with other text in them": "It costs $5 for a\\_b **now** or $6, `$x$` and $\\{a\\}$ end",
  "in a heading": "## The $\\{a\\}$ end",
  "in a quote": "> The $\\{a,\n> b\\}$ end\n>\n> $$\n> \\{b\\} \\\\\n> c\n> $$",
  "in a list": "- The $\\{a\\}$ end\n- $\\,b$\n\n  $$\n  \\{b\\}\n\n  c\n  $$",
  "in a table": "| a | b |\n| - | - |\n| $\\|x\\|$ and $\\{x\\}$ | end |",
  "in a block": "$$\n\\begin{pmatrix} 1 & 2 \\\\\n- 3 & 4* \\end{pmatrix} \\{end\n$$",
  "in a block with blank lines": "$$\n  a \\\\\n\n\n# b \\{end\\}\n$$",
  "in a block among lines": "Here:\n$$\n\\{a\\} \\\\\nb\n$$\nthe end",
  "in a block after a dollar": "It costs $5:\n$$\n\\{a\\} \\\\\nb\n$$\nso $x$ end",
  "in a block after two dollars": "Costs $$5:\n$$\n\\{a\\}\n$$\nend",
  "in a block after dollars in code": "`$$` opens a block:\n$$\n\\{a\\}\n\nb\n$$\nend",
  "in a line after an address with a dollar": "See <https://a.b/x$y> and $\\{a\\}$ end",
  "in a line that starts with spaces": "&#x20;   $\\{a\\}$ end",
  "in a line with a dollar in code": "Costs $5 for a_b, `$H` or \\*x* end",
};

for (const [name, formula] of Object.entries(formulas)) {
  test(`an edit keeps the backslashes of formulas ${name}`, async () => {
    const id = create(`Formulas\n\n${formula}\n\nOther \\{ $\\{o\\}$ text`);
    await edit(id);
    assert.ok((await text().innerText()).includes("\\{"));
    await select("end");
    await type("ends");
    await done();
    assert.equal(contentOf(id), `Formulas\n\n${formula.replace("end", "ends")}\n\nOther \\{ $\\{o\\}$ text`);
  });
}

test("a formula that is typed is saved as it is typed", async () => {
  const id = create("Formulas\n\nText");
  await edit(id);
  await type(" $\\{a_1,\\, b\\}$ and $x*y*z$, but 2 * 3 * 4 and $5");
  await press("Enter");
  await press("Enter");
  await type("$$");
  await press("Enter");
  await type("\\{a\\} \\\\");
  await press("Enter");
  await type("b_1");
  await press("Enter");
  await type("$$");
  await done();
  assert.equal(contentOf(id), "Formulas\n\nText $\\{a_1,\\, b\\}$ and $x*y*z$, but 2 * 3 * 4 and $5\n\n$$\n\\{a\\} \\\\\nb_1\n$$");
  assert.equal(await page.locator("article .katex").count(), 3);
});

test("a list among lines between dollars stays a text", async () => {
  const id = create("Prices\n\nIt costs $5");
  await edit(id);
  await press("Enter");
  await type("x- or $6");
  await press("Home");
  await press("Delete");
  await done();
  assert.equal(contentOf(id), "Prices\n\nIt costs $5\n\\- or $6");
});

test("two dollars that open nothing change nothing else", async () => {
  const rest = "After 2*3 and a_b\n\n- two 2 * 3\n\n## Head a*b\n\n$\\{a\\}$";
  const id = create(`Prices\n\nText\n\n${rest}`);
  await edit(id);
  await select("Text");
  await type("$$ cheap");
  await done();
  assert.equal(contentOf(id), `Prices\n\n$$ cheap\n\n${rest}`);

  await edit(id);
  await select("$$ cheap");
  await type("Text");
  await done();
  assert.equal(contentOf(id), `Prices\n\nText\n\n${rest}`);
});

for (const line of ["## $$ \\*cheap* end", "| $$ \\*x* | end |\n| - | - |\n| a | b |", "**$$ \\*3 end** b", "$$$\na\n$$\n\nend", "Text\n$$ or $$\n$$ end\n\nx"]) {
  test(`dollars that are no formula keep the text around them: ${JSON.stringify(line)}`, async () => {
    const id = create(`Prices\n\n${line}`);
    await edit(id);
    await select("end");
    await type("ends");
    await done();
    assert.equal(contentOf(id), `Prices\n\n${line.replace("end", "ends")}`);
  });
}
