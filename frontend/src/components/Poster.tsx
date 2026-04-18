import type { Show } from '../types';
import { posterHatch } from '../utils';

interface Props {
  show: Show;
  onClick?: (show: Show) => void;
  width?: number;
  showTitle?: boolean;
  showProgress?: boolean;
}

export function Poster({ show, onClick, width, showTitle = false, showProgress = true }: Props) {
  const w = width !== undefined ? { width } : {};
  return (
    <div className="poster" style={w} onClick={() => onClick && onClick(show)}>
      <div className="poster-placeholder" style={{ ...posterHatch(show.hue), position: 'absolute', inset: 0 }}>
        <div className="label">{show.label || show.title}</div>
      </div>
      {show.status && <div className={`status-dot status-${show.status}`} />}
      <div className="overlay" />
      <div className="title">{show.title}</div>
      {showProgress && show.total > 1 && show.progress > 0 && show.progress < show.total && (
        <div className="progress">
          <div className="bar" style={{ width: `${(show.progress / show.total) * 100}%` }} />
        </div>
      )}
      {showTitle && (
        <div
          style={{
            position: 'absolute',
            bottom: 0,
            left: 0,
            right: 0,
            padding: '8px 10px',
            background: 'rgba(0,0,0,0.72)',
            color: '#fff',
            fontSize: 12,
            fontWeight: 600,
            lineHeight: 1.25,
          }}
        >
          {show.title}
          {show.total > 1 && (
            <div style={{ fontSize: 10, fontWeight: 400, opacity: 0.7, marginTop: 2 }}>
              {show.progress}/{show.total}
            </div>
          )}
        </div>
      )}
    </div>
  );
}
