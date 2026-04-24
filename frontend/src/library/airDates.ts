type ParsedAirDate =
  | { precision: 'date'; date: Date }
  | { precision: 'dateTime'; date: Date };

const MONTH_LABELS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];

function parseAirDate(airDate: string | null | undefined): ParsedAirDate | null {
  if (!airDate) return null;

  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(airDate);
  if (match) {
    const [, year, month, day] = match;
    const parsed = new Date(Number(year), Number(month) - 1, Number(day));
    if (
      Number.isNaN(parsed.getTime()) ||
      parsed.getFullYear() !== Number(year) ||
      parsed.getMonth() !== Number(month) - 1 ||
      parsed.getDate() !== Number(day)
    ) {
      return null;
    }
    return { precision: 'date', date: parsed };
  }

  const parsed = new Date(airDate);
  return Number.isNaN(parsed.getTime()) ? null : { precision: 'dateTime', date: parsed };
}

function startOfLocalDay(date: Date): Date {
  return new Date(date.getFullYear(), date.getMonth(), date.getDate());
}

function sameLocalDay(a: Date, b: Date): boolean {
  return (
    a.getFullYear() === b.getFullYear() &&
    a.getMonth() === b.getMonth() &&
    a.getDate() === b.getDate()
  );
}

function calendarDateLabel(date: Date, now: Date): string {
  if (sameLocalDay(date, now)) return 'Today';

  const label = `${MONTH_LABELS[date.getMonth()]} ${date.getDate()}`;
  return date.getFullYear() === now.getFullYear() ? label : `${label}, ${date.getFullYear()}`;
}

function preciseTimeUntil(target: Date, now: Date): string {
  const diff = target.getTime() - now.getTime();
  if (diff <= 0) return 'Today';

  const minutes = Math.floor(diff / 60_000);
  const hours = Math.floor(minutes / 60);
  const days = Math.floor(hours / 24);

  if (days > 0) return `${days}d ${hours % 24}h ${minutes % 60}m`;
  if (hours > 0) return `${hours}h ${minutes % 60}m`;
  return `${minutes}m`;
}

export function isEpisodeUnaired(airDate: string | null | undefined, now: Date = new Date()): boolean {
  if (!airDate) return true;

  const parsed = parseAirDate(airDate);
  if (!parsed) return false;

  if (parsed.precision === 'dateTime') {
    return parsed.date.getTime() > now.getTime();
  }

  return parsed.date.getTime() > startOfLocalDay(now).getTime();
}

export function timeUntilAir(airDate: string | null | undefined, now: Date = new Date()): string {
  const target = parseAirDate(airDate);
  if (!target) return 'TBD';

  if (target.precision === 'date') {
    return calendarDateLabel(target.date, now);
  }

  return preciseTimeUntil(target.date, now);
}
