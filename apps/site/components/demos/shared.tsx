export interface DemoProps {
  /** Zero-based index. The last step equals delays.length. */
  step: number;
  /** A direct action takes over playback unless asked to continue for one or all steps. */
  go: (step: number, resume?: boolean | "once") => void;
  en: boolean;
  hero: boolean;
}

const icons = {
  Codex: "codex-app",
  "Claude Code": "claude-code",
  Antigravity: "antigravity",
  Pi: "pi",
};

export function Agent({ name }: { name: keyof typeof icons }) {
  return (
    <span className="agent">
      <img src={"/studio/" + icons[name] + ".svg"} alt="" />
      {name}
    </span>
  );
}
