function parseLocalAirDate(airDate: string | null | undefined): Date | null {
  if (!airDate) return null;

  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(airDate);
  if (match) {
    const [, year, month, day] = match;
    const parsed = new Date(Number(year), Number(month) - 1, Number(day));
    return Number.isNaN(parsed.getTime()) ? null : parsed;
  }

  const parsed = new Date(airDate);
  return Number.isNaN(parsed.getTime()) ? null : parsed;
}

function startOfLocalDay(date: Date): Date {
  return new Date(date.getFullYear(), date.getMonth(), date.getDate());
}

export function isEpisodeUnaired(airDate: string | null | undefined, now: Date = new Date()): boolean {
  if (!airDate) return true;

  const parsed = parseLocalAirDate(airDate);
  if (!parsed) return false;

  return parsed.getTime() > startOfLocalDay(now).getTime();
}

export function timeUntilAir(airDate: string | null | undefined, now: Date = new Date()): string {
  const target = parseLocalAirDate(airDate);
  if (!target) return 'TBD';

  const diff = target.getTime() - now.getTime();
  if (diff <= 0) return 'Today';

  const minutes = Math.floor(diff / 60_000);
  const hours = Math.floor(minutes / 60);
  const days = Math.floor(hours / 24);

  if (days > 0) return `${days}d ${hours % 24}h ${minutes % 60}m`;
  if (hours > 0) return `${hours}h ${minutes % 60}m`;
  return `${minutes}m`;
}
