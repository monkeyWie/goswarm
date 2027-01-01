import assert from "node:assert/strict";
import { test } from "node:test";
import {
  approvalStep,
  delays,
  scene,
  suggestions,
} from "./components/demos/local-story";

test("the hero chooses real picker options before sending each turn", () => {
  for (const en of [false, true]) {
    const frames = Array.from({ length: delays.length + 1 }, (_, i) =>
      scene(i, en),
    );
    const choices = [];
    for (const [i, frame] of frames.entries()) {
      const picker = suggestions(frame.message);
      if (!picker) continue;
      assert.ok(picker.options.length);
      choices.push([picker.trigger, picker.options[0]]);
      assert.deepEqual(frames[i + 1].message.refs, [
        ...frame.message.refs,
        picker.options[0],
      ]);
    }
    assert.deepEqual(choices, [
      ["@", "SignIn.tsx"],
      ["#", "Claude Code"],
      ["#", "Antigravity"],
      ["#", "Mac mini"],
      ["#", "Windows 11"],
    ]);
    const sends = frames.filter((frame) => frame.sending);
    assert.deepEqual(
      sends.map((frame) => frame.message),
      [frames[0].task, frames[0].check],
    );
    assert.ok(!sends[0].team && sends[1].reviewed && !sends[1].devices);
    assert.equal(
      frames.findIndex((frame) => frame.phone),
      approvalStep,
    );
    assert.equal(frames[approvalStep].phase, "approval");
    assert.equal(frames[approvalStep - 1].devices, true);
    assert.equal(frames[approvalStep + 1].phase, "testing");
    assert.equal(frames.at(-1)?.phase, "done");
    assert.equal(frames.at(-1)?.busy, false);
  }
});

test("manual references preserve the draft, filter targets and ignore email addresses", () => {
  assert.deepEqual(
    suggestions({ refs: [], text: "看一下@sign" })?.before,
    "看一下",
  );
  assert.deepEqual(suggestions({ refs: [], text: "Ask #cla" })?.options, [
    "Claude Code",
  ]);
  assert.deepEqual(
    suggestions({ refs: ["Mac mini"], text: "#mAc" })?.options,
    [],
  );
  assert.equal(suggestions({ refs: [], text: "alex@example.com" }), undefined);
});
