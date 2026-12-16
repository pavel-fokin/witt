const clock = new Intl.DateTimeFormat("en", { hour: "2-digit", minute: "2-digit", hourCycle: "h23" });
const monthDay = new Intl.DateTimeFormat("en", { month: "long", day: "numeric" });
const monthDayYear = new Intl.DateTimeFormat("en", { month: "long", day: "numeric", year: "numeric" });
const month = new Intl.DateTimeFormat("en", { month: "long" });
const monthYear = new Intl.DateTimeFormat("en", { month: "long", year: "numeric" });

/** How many midnights have passed since, in the reader's time zone. */
function daysSince(date: Date, now: Date): number {
  const midnight = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();

  // A day with a clock change is an hour shorter or longer.
  return Math.round((midnight(now) - midnight(date)) / 86_400_000);
}

/** "Today, 14:20", "Yesterday, 19:05", "December 12, 11:32", with the year if it is not this one. */
export function formatDateTime(iso: string): string {
  const date = new Date(iso);
  const now = new Date();
  const days = daysSince(date, now);
  const sameYear = date.getFullYear() === now.getFullYear();
  const day = days <= 0 ? "Today" : days === 1 ? "Yesterday" : (sameYear ? monthDay : monthDayYear).format(date);

  return `${day}, ${clock.format(date)}`;
}

/** Cuts a list, newest first, into "Today", "Previous 7 days" and then months. */
export function groupByTime<T extends { updatedAt: string }>(items: T[]): { label: string; items: T[] }[] {
  const now = new Date();
  const groups: { label: string; items: T[] }[] = [];

  for (const item of items) {
    const date = new Date(item.updatedAt);
    const days = daysSince(date, now);
    const sameYear = date.getFullYear() === now.getFullYear();
    const label = days <= 0 ? "Today" : days <= 7 ? "Previous 7 days" : (sameYear ? month : monthYear).format(date);

    const last = groups.at(-1);
    if (last?.label === label) last.items.push(item);
    else groups.push({ label, items: [item] });
  }

  return groups;
}
