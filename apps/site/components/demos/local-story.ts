// Every beat updates the same conversation. Only the unattended tour loops.
const timing = {
  plan: 3000,
  file: 1600,
  claude: 1600,
  antigravity: 1550,
  assign: 1800,
  sendTeam: 950,
  implement: 2100,
  optimize: 2000,
  review: 1800,
  mac: 1600,
  windows: 1550,
  verify: 1600,
  sendDevices: 900,
  sync: 2100,
  approval: 3600,
  testing: 1700,
  safariDone: 1400,
};
export const delays = Object.values(timing);
const phases = Object.keys(timing) as (keyof typeof timing)[];
export const approvalStep = phases.indexOf("approval");

export const members = ["Claude Code", "Antigravity"] as const;
export const machines = ["Mac mini", "Windows 11"] as const;
export const files = ["SignIn.tsx", "SignIn.test.tsx", "auth.ts"] as const;
export type Target =
  (typeof members)[number] | (typeof machines)[number] | (typeof files)[number];
export type Message = { refs: Target[]; text: string };
export const empty: Message = { refs: [], text: "" };

export function scene(step: number, en: boolean) {
  const phase = step < phases.length ? phases[step] : "done";
  const from = (name: keyof typeof timing) => step >= phases.indexOf(name);
  const task: Message = {
    refs: [files[0], ...members],
    text: en
      ? "Claude Code, build it. Antigravity, speed up page load."
      : "Claude Code 实现，Antigravity 优化首屏加载。",
  };
  const check: Message = {
    refs: [...machines],
    text: en
      ? "Test password reset on both computers."
      : "在这两台电脑上验收找回密码功能。",
  };
  const selecting: Partial<Record<keyof typeof timing | "done", Message>> = {
    file: { refs: [], text: "@" },
    claude: { refs: [files[0]], text: "#" },
    antigravity: { refs: [files[0], members[0]], text: "#" },
    assign: task,
    sendTeam: task,
    mac: { refs: [], text: "#Mac" },
    windows: { refs: [machines[0]], text: "#Win" },
    verify: check,
    sendDevices: check,
  };
  return {
    phase,
    task,
    check,
    message: selecting[phase] ?? empty,
    typing: phase === "assign" || phase === "verify",
    sending: phase === "sendTeam" || phase === "sendDevices",
    team: from("implement"),
    reviewed: from("review"),
    devices: from("sync"),
    phone: from("approval"),
    busy:
      (from("implement") && !from("review")) ||
      (from("sync") && phase !== "done"),
    startTeam: phases.indexOf("implement"),
    startDevices: phases.indexOf("sync"),
  };
}
export type Scene = ReturnType<typeof scene>;

export function suggestions({ refs, text }: Message) {
  const match = /(?:^|[\s\p{Script=Han}，、。])([@#])([^\s@#]*)$/u.exec(text);
  if (!match) return;
  const [, trigger, query] = match;
  const options: Target[] =
    trigger === "@" ? [...files] : [...members, ...machines];
  return {
    trigger,
    before: text.slice(0, -query.length - 1),
    options: options.filter(
      (name) =>
        !refs.includes(name) &&
        name.toLowerCase().includes(query.toLowerCase()),
    ),
  };
}
