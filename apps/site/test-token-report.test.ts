import assert from "node:assert/strict";
import { test } from "node:test";
import {
  compact,
  devices,
  peakDay,
  ranges,
  todayCount,
  tokenReport,
} from "./components/demos/token-report";

test("the quota preview and date ranges agree with daily usage across devices", () => {
  const all = tokenReport("", 1, null, 0, true);
  assert.equal(all.daily.length, 52 * 7);
  assert.equal(compact(all.total), todayCount);
  const sources = devices.map((device) =>
    tokenReport(device, 1, null, 0, true),
  );
  for (const [i, day] of all.daily.entries())
    assert.equal(
      day.total,
      sources.reduce((sum, s) => sum + s.daily[i].total, 0),
    );
  for (const device of ["", ...devices])
    for (const [i, range] of ranges.entries()) {
      const report = tokenReport(device, range, null, 0, true);
      assert.equal(report.totals[i], report.total);
    }
});

test("selecting the highlighted day preserves the range totals and reconciles every breakdown", () => {
  const week = tokenReport("", 7, null, 0, true);
  assert.equal(
    week.daily[peakDay].total,
    Math.max(...week.daily.map((d) => d.total)),
  );
  for (const group of [0, 1, 2, 3]) {
    const day = tokenReport("", 7, peakDay, group, false);
    assert.equal(day.total, week.daily[peakDay].total);
    assert.deepEqual(day.totals, week.totals);
    assert.equal(day.total, day.input + day.output + day.read + day.write);
    for (const row of day.rows)
      assert.equal(
        row.total,
        row.children.reduce((sum, child) => sum + child.amount, 0),
      );
  }
});
