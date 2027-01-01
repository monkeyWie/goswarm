// One series per session. The preview, heatmap and breakdown use the same readings.
const sessions = [
  {
    agent: "Codex",
    model: "GPT-5.4",
    device: "MacBook Pro",
    title: ["Refactor the session list", "重构会话列表"],
    today: 86000,
    mix: [24, 12, 60],
  },
  {
    agent: "Claude Code",
    model: "Sonnet 4.6",
    device: "Windows 11",
    title: ["Review sync changes", "审查多设备同步"],
    today: 68000,
    mix: [18, 14, 62],
  },
  {
    agent: "Codex",
    model: "GPT-5.4",
    device: "MacBook Pro",
    title: ["Finish sidebar interactions", "完成侧边栏交互设计"],
    today: 36000,
    mix: [30, 16, 48],
  },
] as const;

export const devices = [...new Set(sessions.map((s) => s.device))];
export const ranges = [1, 7, 30];
export const reportDay = Date.UTC(2026, 11, 29);
const dayCount = 52 * 7;
export const peakDay = dayCount - 4;
const days = Array.from({ length: dayCount }, (_, i) => {
  const offset = dayCount - 1 - i;
  const date = new Date(reportDay - offset * 86400000);
  const weekend = [0, 6].includes(date.getUTCDay());
  return {
    date: date.toISOString().slice(5, 10).replace("-", "/"),
    values: sessions.map((s, j) => {
      if (!offset) return s.today;
      if (i === peakDay) return [112000, 468000, 36000][j];
      const activity =
        Math.abs(Math.sin((i + 1) * 17.71 + j * 73.2) * 10000) % 1;
      if (activity < 0.16 || (weekend && activity < 0.83)) return 0;
      return (
        Math.round(activity ** 2 * (40 + i / 2) * (weekend ? 0.42 : 1)) * 1000
      );
    }),
  };
});

const sum = (values: number[]) => values.reduce((a, b) => a + b, 0);
export function compact(n: number) {
  const unit = n >= 1e6 ? 1e6 : n >= 1000 ? 1000 : 1;
  return (
    Number((n / unit).toFixed(2)) +
    (unit === 1e6 ? "M" : unit === 1000 ? "K" : "")
  );
}
export function percent(n: number, total: number) {
  return total ? Number(((100 * n) / total).toFixed(1)) + "%" : "—";
}
export function tokenReport(
  device: string,
  period: number,
  day: number | null,
  group: number,
  en: boolean,
) {
  const daily = days.map(({ date, values }) => ({
    date,
    total: sum(
      values.filter((_, i) => !device || sessions[i].device === device),
    ),
  }));
  const totals = ranges.map((n) => sum(daily.slice(-n).map((d) => d.total)));
  const selected = day === null ? days.slice(-period) : [days[day]];
  const active = (day === null ? daily.slice(-period) : [daily[day]]).filter(
    (d) => d.total > 0,
  ).length;
  type Row = {
    name: string;
    total: number;
    input: number;
    output: number;
    read: number;
    write: number;
    children: { label: string; amount: number }[];
  };
  const rows = new Map<string, Row>();
  let count = 0;
  sessions.forEach((s, i) => {
    if (device && s.device !== device) return;
    const amount = sum(selected.map((d) => d.values[i]));
    if (!amount) return;
    count++;
    const title = s.title[en ? 0 : 1];
    const name = [s.agent, s.model, s.device, title][group];
    const row = rows.get(name) ?? {
      name,
      total: 0,
      input: 0,
      output: 0,
      read: 0,
      write: 0,
      children: [],
    };
    const [input, output, read] = s.mix.map((v) => (amount * v) / 100);
    row.total += amount;
    row.input += input;
    row.output += output;
    row.read += read;
    row.write += amount - input - output - read;
    row.children.push({
      label: group === 3 ? s.device + " · " + s.model : title,
      amount,
    });
    rows.set(name, row);
  });
  const sorted = [...rows.values()].sort((a, b) => b.total - a.total);
  const add = (key: "total" | "input" | "output" | "read" | "write") =>
    sum(sorted.map((row) => row[key]));
  return {
    daily,
    totals,
    active,
    count,
    rows: sorted,
    total: add("total"),
    input: add("input"),
    output: add("output"),
    read: add("read"),
    write: add("write"),
  };
}
export const todayCount = compact(sum(days[days.length - 1].values));
