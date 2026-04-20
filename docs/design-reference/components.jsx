// Shared components — Navbar, Poster, Avatar, Sparkline, etc.

function Avatar({ name, hue = 28, size = 32, onClick }) {
  const initials = (name || '??').slice(0, 2).toUpperCase();
  return (
    <div
      onClick={onClick}
      style={{
        width: size, height: size,
        borderRadius: '50%',
        background: `oklch(55% 0.08 ${hue})`,
        display: 'inline-flex',
        alignItems: 'center',
        justifyContent: 'center',
        fontWeight: 600,
        fontSize: size * 0.4,
        color: '#fff',
        flexShrink: 0,
        cursor: onClick ? 'pointer' : 'default',
      }}
    >
      {initials}
    </div>
  );
}

function Poster({ show, onClick, width = null, showTitle = false, showProgress = true }) {
  const w = width ? { width } : {};
  return (
    <div className="poster" style={w} onClick={() => onClick && onClick(show)}>
      <div className="poster-placeholder" style={{ ...posterHatch(show.hue), position: 'absolute', inset: 0 }}>
        <div className="label">{show.label || show.title}</div>
      </div>
      {show.status && <div className={`status-dot status-${show.status}`} />}
      <div className="overlay" />
      <div className="title">{show.title}</div>
      {showProgress && show.total > 1 && show.progress > 0 && show.progress < show.total && (
        <div className="progress"><div className="bar" style={{ width: `${(show.progress / show.total) * 100}%` }} /></div>
      )}
      {showTitle && (
        <div style={{ position: 'absolute', bottom: 0, left: 0, right: 0, padding: '8px 10px', background: 'rgba(0,0,0,0.72)', color: '#fff', fontSize: 12, fontWeight: 600, lineHeight: 1.25 }}>
          {show.title}
          {show.progress !== undefined && show.total > 1 && (
            <div style={{ fontSize: 10, fontWeight: 400, opacity: 0.7, marginTop: 2 }}>{show.progress}/{show.total}</div>
          )}
        </div>
      )}
    </div>
  );
}

function Navbar({ current, onNav, theme, onToggleTheme }) {
  const [searchFocus, setSearchFocus] = React.useState(false);
  const [searchQ, setSearchQ] = React.useState('');
  const results = searchQ ? QT_DATA.shows.filter(s => s.title.toLowerCase().includes(searchQ.toLowerCase())).slice(0, 5) : [];

  const items = [
    { id: 'home', label: 'Home' },
    { id: 'profile', label: 'Profile' },
    { id: 'shows', label: 'Shows List' },
    { id: 'movies', label: 'Movies List' },
    { id: 'browse', label: 'Browse' },
  ];

  return (
    <nav style={{
      position: 'sticky', top: 0, zIndex: 100,
      background: 'var(--bg)',
      borderBottom: '1px solid var(--border-soft)',
    }}>
      <div className="container" style={{ display: 'flex', alignItems: 'center', gap: 24, height: 60 }}>
        {/* Logo */}
        <button onClick={() => onNav('home')} style={{ display: 'flex', alignItems: 'center', gap: 8, fontWeight: 700, fontSize: 16, letterSpacing: '-0.01em' }}>
          <span style={{ color: 'var(--accent)', display: 'inline-flex' }}><DuckMark size={22} /></span>
          <span>QuackTrack</span>
        </button>

        {/* Nav */}
        <div style={{ display: 'flex', gap: 2, marginLeft: 12 }}>
          {items.map(i => (
            <button
              key={i.id}
              onClick={() => onNav(i.id)}
              style={{
                padding: '8px 14px',
                fontSize: 13,
                fontWeight: 500,
                color: current === i.id ? 'var(--text)' : 'var(--text-dim)',
                borderRadius: 6,
                position: 'relative',
              }}
              onMouseEnter={(e) => e.currentTarget.style.color = 'var(--text)'}
              onMouseLeave={(e) => e.currentTarget.style.color = current === i.id ? 'var(--text)' : 'var(--text-dim)'}
            >
              {i.label}
              {current === i.id && (
                <div style={{ position: 'absolute', bottom: -19, left: 14, right: 14, height: 2, background: 'var(--accent)', borderRadius: 2 }} />
              )}
            </button>
          ))}
        </div>

        {/* Search */}
        <div style={{ flex: 1, maxWidth: 360, marginLeft: 'auto', position: 'relative' }}>
          <div style={{
            display: 'flex', alignItems: 'center', gap: 8,
            padding: '8px 12px',
            background: 'var(--bg-card)',
            border: `1px solid ${searchFocus ? 'var(--accent)' : 'var(--border)'}`,
            borderRadius: 8,
            transition: 'border-color 0.15s',
          }}>
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" style={{ color: 'var(--text-mute)' }}>
              <circle cx="11" cy="11" r="8" /><path d="m21 21-4.35-4.35" />
            </svg>
            <input
              placeholder="Search shows, movies, people…"
              value={searchQ}
              onChange={(e) => setSearchQ(e.target.value)}
              onFocus={() => setSearchFocus(true)}
              onBlur={() => setTimeout(() => setSearchFocus(false), 150)}
              style={{ flex: 1, background: 'transparent', border: 'none', outline: 'none', color: 'var(--text)', fontSize: 13, fontFamily: 'inherit' }}
            />
          </div>

          {searchFocus && results.length > 0 && (
            <div style={{
              position: 'absolute', top: 'calc(100% + 6px)', left: 0, right: 0,
              background: 'var(--bg-elev)',
              border: '1px solid var(--border)',
              borderRadius: 10,
              boxShadow: 'var(--shadow)',
              padding: 6,
              zIndex: 200,
            }}>
              {results.map(s => (
                <button
                  key={s.id}
                  onMouseDown={() => { onNav('show'); setSearchQ(''); }}
                  style={{
                    display: 'flex', alignItems: 'center', gap: 10,
                    width: '100%', padding: 8, borderRadius: 6, textAlign: 'left',
                  }}
                  onMouseEnter={(e) => e.currentTarget.style.background = 'var(--bg-hover)'}
                  onMouseLeave={(e) => e.currentTarget.style.background = 'transparent'}
                >
                  <div style={{ width: 30, height: 44, borderRadius: 4, ...posterHatch(s.hue), flexShrink: 0 }} />
                  <div style={{ flex: 1, minWidth: 0 }}>
                    <div style={{ fontSize: 13, fontWeight: 500, whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' }}>{s.title}</div>
                    <div style={{ fontSize: 11, color: 'var(--text-dim)' }}>{s.type} · {s.year}</div>
                  </div>
                  {s.score > 0 && <div style={{ fontSize: 11, color: 'var(--accent)', fontWeight: 600 }}>{s.score.toFixed(1)}</div>}
                </button>
              ))}
            </div>
          )}
        </div>

        {/* Right side actions */}
        <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
          <button className="btn-ghost btn" onClick={onToggleTheme} title="Toggle theme" style={{ padding: 8 }}>
            {theme === 'dark' ? (
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41"/></svg>
            ) : (
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"/></svg>
            )}
          </button>
          <button className="btn-ghost btn" style={{ padding: 8, position: 'relative' }}>
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><path d="M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9"/><path d="M10.3 21a1.94 1.94 0 0 0 3.4 0"/></svg>
            <span style={{ position: 'absolute', top: 6, right: 6, width: 6, height: 6, borderRadius: 3, background: 'var(--accent)' }} />
          </button>
          <Avatar name={QT_DATA.user.avatar} hue={28} size={30} onClick={() => onNav('profile')} />
        </div>
      </div>
    </nav>
  );
}

// Tiny sparkline for stats
function Sparkline({ data, height = 32, color = 'var(--accent)' }) {
  const max = Math.max(...data);
  const min = Math.min(...data);
  const range = max - min || 1;
  const w = 100;
  const pts = data.map((v, i) => {
    const x = (i / (data.length - 1)) * w;
    const y = height - ((v - min) / range) * (height - 2) - 1;
    return `${x},${y}`;
  }).join(' ');
  return (
    <svg width="100%" height={height} viewBox={`0 0 ${w} ${height}`} preserveAspectRatio="none">
      <polyline points={pts} fill="none" stroke={color} strokeWidth="1.5" vectorEffect="non-scaling-stroke" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  );
}

Object.assign(window, { Avatar, Poster, Navbar, Sparkline });
