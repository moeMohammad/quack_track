import { countryFlagEmoji } from './utils';
import {
  formatWatchRegionLabel,
  listWatchRegionCodes,
} from './watchRegion';

function formatWatchRegionOption(code: string): string {
  return `${countryFlagEmoji(code)} ${code}`;
}

interface WatchRegionSelectProps {
  region: string | undefined;
  onChange: (region: string) => void;
}

export function WatchRegionSelect({ region, onChange }: WatchRegionSelectProps) {
  const options = listWatchRegionCodes();
  const value = region ?? '';

  return (
    <select
      className="watch-region-select"
      aria-label="Your country for streaming availability"
      title={value ? formatWatchRegionLabel(value) : undefined}
      value={value}
      onChange={(event) => onChange(event.target.value)}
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
