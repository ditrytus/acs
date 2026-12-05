// When a scheduled prompt comes next. Nothing here touches the page.

// The lowest and highest value of each field of a cron rule: minute, hour, day
// of the month, month and day of the week, where 0 and 7 are Sunday.
const FIELDS = [[0, 59], [0, 23], [1, 31], [1, 12], [0, 7]];

// How many days ahead a rule is looked for: past the next 29 February.
const AHEAD = 366 * 4 + 1;

const PART = /^(\*|(\d+)(-(\d+))?)(\/(\d+))?$/;

// valuesOf returns the values that one field of a rule names, in order, or
// null for a field that cannot be read.
function valuesOf(field, [low, high]) {
  const values = new Set();
  for (const part of field.split(",")) {
    const found = PART.exec(part);
    if (!found) return null;
    const [, all, first, , last, , step] = found;
    const from = all === "*" ? low : Number(first);
    const to = all === "*" ? high : last !== undefined ? Number(last) : step ? high : from;
    const by = Number(step || 1);
    if (from < low || to > high || from > to || !by) return null;
    for (let v = from; v <= to; v += by) values.add(v);
  }
  return [...values].sort((a, b) => a - b);
}

// nextRun returns the first time after from, in milliseconds, that rule names
// in local time. rule has the five fields of cron: numbers, "*", ranges, lists
// and steps. For any other rule, or one that names no time, it returns null.
export function nextRun(rule, from) {
  const fields = (rule || "").trim().split(/\s+/);
  if (fields.length !== FIELDS.length) return null;
  const read = fields.map((field, i) => valuesOf(field, FIELDS[i]));
  if (read.includes(null)) return null;
  const [minutes, hours, days, months, weekdays] = read;
  // When both fields of the day are set, one of them is enough.
  const [anyDay, anyWeekday] = [fields[2].startsWith("*"), fields[4].startsWith("*")];
  const onDay = (date) => {
    const day = days.includes(date.getDate());
    const weekday = weekdays.includes(date.getDay()) || (date.getDay() === 0 && weekdays.includes(7));
    return anyDay || anyWeekday ? day && weekday : day || weekday;
  };
  const date = new Date(from);
  for (let i = 0; i < AHEAD; i++, date.setDate(date.getDate() + 1)) {
    if (!months.includes(date.getMonth() + 1) || !onDay(date)) continue;
    for (const hour of hours) {
      for (const minute of minutes) {
        const time = new Date(date.getFullYear(), date.getMonth(), date.getDate(), hour, minute).getTime();
        if (time > from) return time;
      }
    }
  }
  return null;
}
