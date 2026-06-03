import { useQueryClient } from '@tanstack/react-query';
import { countryFlagEmoji } from './utils';
import {
  formatWatchRegionLabel,
  getStoredWatchRegion,
  listWatchRegionCodes,
  setStoredWatchRegion,
} from './watchRegion';

function formatWatchRegionOption(code: string): string {
  const flag = countryFlagEmoji(code);
  return flag ? `${flag} ${code}` : code;
}

interface WatchRegionSelectProps {
  region: string | undefined;
  isLoading?: boolean;
}

export function WatchRegionSelect({ region, isLoading }: WatchRegionSelectProps) {
  const queryClient = useQueryClient();
  const options = listWatchRegionCodes();
  const value = getStoredWatchRegion() ?? region ?? '';

  if (isLoading) {
    return <span style={{ fontWeight: 600 }}>—</span>;
  }

  return (
    <select
      className="watch-region-select"
      aria-label="Your country for streaming availability"
      title={value ? formatWatchRegionLabel(value) : undefined}
      value={value}
      onChange={(event) => {
        setStoredWatchRegion(event.target.value);
        void queryClient.invalidateQueries({ queryKey: ['catalog', 'watch-providers'] });
      }}
      style={{
        fontSize: 13,
        fontWeight: 600,
        padding: '6px 10px',
        borderRadius: 8,
        border: '1px solid var(--border)',
        background: 'var(--bg-card)',
        color: 'var(--text)',
        cursor: 'pointer',
        minWidth: 88,
        maxWidth: '100%',
      }}
    >
      {value === '' ? (
        <option value="" disabled>
          —
        </option>
      ) : null}
      {options.map((code) => (
        <option key={code} value={code} title={formatWatchRegionLabel(code)}>
          {formatWatchRegionOption(code)}
        </option>
      ))}
    </select>
  );
}
