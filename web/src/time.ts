const clock = new Intl.DateTimeFormat("en", { hour: "2-digit", minute: "2-digit", hourCycle: "h23" });
const monthDay = new Intl.DateTimeFormat("en", { month: "long", day: "numeric" });
const monthDayYear = new Intl.DateTimeFormat("en", { month: "long", day: "numeric", year: "numeric" });
const weekday = new Intl.DateTimeFormat("en", { weekday: "long" });
const month = new Intl.DateTimeFormat("en", { month: "long" });
const monthYear = new Intl.DateTimeFormat("en", { month: "long", year: "numeric" });

/** How many midnights have passed since, in the reader's time zone. */
function daysSince(date: Date, now: Date): number {
  const midnight = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();

  // A day with a clock change is an hour shorter or longer.
  return Math.round((midnight(now) - midnight(date)) / 86_400_000);
}

/** "Today", "Yesterday", "December 12", with the year if it is not this one. */
function nameDay(iso: string): string {
  const date = new Date(iso);
  const now = new Date();
  const days = daysSince(date, now);
  if (days <= 0) return "Today";
  if (days === 1) return "Yesterday";

  return (date.getFullYear() === now.getFullYear() ? monthDay : monthDayYear).format(date);
}

/** "14:20" */
export const formatTime = (iso: string) => clock.format(new Date(iso));

/** "Today, 14:20", "Yesterday, 19:05", "December 12, 11:32", with the year if it is not this one. */
export const formatDateTime = (iso: string) => `${nameDay(iso)}, ${formatTime(iso)}`;

/** The same at any time it is read: "December 12, 2026, 11:32". */
export const formatFullDateTime = (iso: string) => `${monthDayYear.format(new Date(iso))}, ${clock.format(new Date(iso))}`;

/** The time of a note changed today, the weekday within a week, the date of an older one. */
export function formatDay(iso: string): string {
  const date = new Date(iso);
  const days = daysSince(date, new Date());
  if (days <= 0) return formatTime(iso);
  if (days < 7) return weekday.format(date);

  return nameDay(iso);
}

type Group<T> = { label: string; items: T[] };

/** Cuts a list where the label changes. */
function groupBy<T>(items: T[], labelOf: (item: T) => string): Group<T>[] {
  const groups: Group<T>[] = [];

  for (const item of items) {
    const label = labelOf(item);
    const last = groups.at(-1);
    if (last?.label === label) last.items.push(item);
    else groups.push({ label, items: [item] });
  }

  return groups;
}

/** Cuts a list, newest first, into "Today", "Yesterday", the other days of the week by name, "Previous 30 days" and then months. */
export function groupByTime<T extends { updatedAt: string }>(items: T[]): Group<T>[] {
  const now = new Date();

  return groupBy(items, (item) => {
    const date = new Date(item.updatedAt);
    const days = daysSince(date, now);
    if (days <= 0) return "Today";
    if (days === 1) return "Yesterday";
    if (days < 7) return weekday.format(date);
    if (days <= 30) return "Previous 30 days";

    return (date.getFullYear() === now.getFullYear() ? month : monthYear).format(date);
  });
}

/** Cuts a list, newest first, into days. */
export const groupByDay = <T extends { createdAt: string }>(items: T[]): Group<T>[] => groupBy(items, (item) => nameDay(item.createdAt));
