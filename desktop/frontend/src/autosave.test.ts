import assert from "node:assert/strict";
import { test } from "node:test";
import { Autosave, type Draft } from "./autosave.ts";

function setup() {
  const draft: Draft = { id: "", title: "", content: "" };
  const saves: Draft[] = [];
  const states: string[] = [];
  const control = { fail: false, gate: Promise.resolve() };
  const autosave = new Autosave(
    draft,
    async (value) => {
      saves.push(value);
      await control.gate;
      if (control.fail) throw new Error("disk full");
      return { id: value.id || "new-id" };
    },
    (state) => states.push(state),
    5,
  );
  const write = (content: string) => {
    draft.content = content;
    autosave.changed();
  };
  return { draft, saves, states, control, autosave, write };
}

test("waits for a pause and saves once", async () => {
  const { saves, write } = setup();
  write("a");
  write("ab");
  await new Promise((resolve) => setTimeout(resolve, 30));
  assert.deepEqual(saves.map((value) => value.content), ["ab"]);
});

test("changes made during a save update the same note", async () => {
  const { saves, control, autosave, write } = setup();
  let open = () => {};
  control.gate = new Promise((resolve) => (open = resolve));
  write("a");
  const first = autosave.flush();
  write("ab");
  const second = autosave.flush();
  open();
  assert.deepEqual(await Promise.all([first, second]), [true, true]);
  assert.deepEqual(saves.map((value) => [value.id, value.content]), [["", "a"], ["new-id", "ab"]]);
});

test("keeps changes after a failure and can retry", async () => {
  const { saves, states, control, autosave, write } = setup();
  control.fail = true;
  write("a");
  assert.equal(await autosave.flush(), false);
  assert.equal(states.at(-1), "failed");
  control.fail = false;
  assert.equal(await autosave.flush(), true);
  assert.equal(saves.length, 2);
});

test("does not create blank notes or save discarded changes", async () => {
  const { saves, autosave, write } = setup();
  write("  \n");
  assert.equal(await autosave.flush(), true);
  write("a");
  await autosave.discard();
  assert.equal(await autosave.flush(), true);
  assert.equal(saves.length, 0);
});
