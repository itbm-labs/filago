/** Date functions for values such as "2026-03-05" and "2026-03-05T14:30", without time zones. */

export function toISODate(year: number, month: number, day: number): string {
  const pad = (part: number, length = 2) => String(part).padStart(length, '0');
  // Date corrects a day or month out of range, for example day 32.
  const date = new Date(year, month, day);
  return `${pad(date.getFullYear(), 4)}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
}

/** Splits an ISO value into its parts. Returns null when the value is not a date. */
export function parseISODate(
  iso: string,
): { year: number; month: number; day: number; date: string; time: string } | null {
  const match = /^((\d{4})-(\d{2})-(\d{2}))(?:[T ](\d{2}:\d{2}(?::\d{2})?))?/.exec(iso);
  if (!match) return null;
  return {
    date: match[1],
    year: Number(match[2]),
    month: Number(match[3]) - 1,
    day: Number(match[4]),
    time: match[5] ?? '',
  };
}

export function monthName(month: number, locale: string, style: 'long' | 'short' = 'long'): string {
  return new Intl.DateTimeFormat(locale, { month: style }).format(new Date(2026, month, 1));
}

/** The first day of the week in a locale. 0 is Sunday. */
export function firstWeekday(locale: string): number {
  const info = new Intl.Locale(locale) as Intl.Locale & {
    getWeekInfo?: () => { firstDay: number };
    weekInfo?: { firstDay: number };
  };
  return ((info.getWeekInfo?.() ?? info.weekInfo)?.firstDay ?? 1) % 7;
}

/** The short names of the weekdays. The list starts at the first day of the week. */
export function weekdayNames(locale: string): string[] {
  const format = new Intl.DateTimeFormat(locale, { weekday: 'short' });
  // 1 February 2026 is a Sunday.
  return Array.from({ length: 7 }, (_, index) =>
    format.format(new Date(2026, 1, 1 + firstWeekday(locale) + index)),
  );
}

/**
 * Formats an ISO date for display. Supported tokens: YYYY or Y, MMMM, MMM or M, MM or m,
 * DD or d, D, HH or H, mm or i, ss or s. Without a format, the locale sets the format.
 */
export function formatDateDisplay(
  iso: string,
  displayFormat?: string,
  includeTime = false,
  locale = 'en',
): string {
  const parsed = parseISODate(iso);
  if (!parsed) return iso;
  const { year, month, day, date, time } = parsed;
  if (!displayFormat) {
    const text = new Intl.DateTimeFormat(locale, { dateStyle: 'medium' }).format(
      new Date(year, month, day),
    );
    return includeTime && time ? `${text} ${time}` : text;
  }

  const [yyyy, mm, dd] = date.split('-');
  const [hours = '00', minutes = '00', seconds = '00'] = time ? time.split(':') : [];
  const tokens: Record<string, string> = {
    YYYY: yyyy,
    Y: yyyy,
    MMMM: monthName(month, locale),
    MMM: monthName(month, locale, 'short'),
    M: monthName(month, locale, 'short'),
    MM: mm,
    m: mm,
    DD: dd,
    d: dd,
    D: String(day),
    HH: hours,
    H: hours,
    mm: minutes,
    i: minutes,
    ss: seconds,
    s: seconds,
  };
  // Replace every token in one pass so that inserted text, such as "Mar", is not parsed again.
  const text = displayFormat.replace(/([A-Za-z])\1*/g, (run) => tokens[run] ?? run);
  return includeTime && time && !displayFormat.includes('H') ? `${text} ${time}` : text;
}
