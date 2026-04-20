// App shell + routing + tweaks

function App() {
  const defaults = window.__TWEAK_DEFAULTS || { theme: 'dark', accentHue: 60, accentChroma: 0.15 };
  const [page, setPage] = React.useState(() => localStorage.getItem('qt-page') || 'home');
  const [theme, setTheme] = React.useState(defaults.theme);
  const [accentHue, setAccentHue] = React.useState(defaults.accentHue);
  const [accentChroma, setAccentChroma] = React.useState(defaults.accentChroma);
  const [editMode, setEditMode] = React.useState(false);

  // Persist route
  React.useEffect(() => { localStorage.setItem('qt-page', page); window.scrollTo(0, 0); }, [page]);

  // Apply theme + accent to root
  React.useEffect(() => {
    document.documentElement.setAttribute('data-theme', theme);
    const root = document.documentElement;
    const L = theme === 'dark' ? 75 : 62;
    root.style.setProperty('--accent', `oklch(${L}% ${accentChroma} ${accentHue})`);
    root.style.setProperty('--accent-soft', `oklch(${Math.min(L + 12, 92)}% ${accentChroma * 0.8} ${accentHue})`);
    root.style.setProperty('--accent-deep', `oklch(${L - 15}% ${accentChroma} ${accentHue})`);
  }, [theme, accentHue, accentChroma]);

  // Tweaks protocol
  React.useEffect(() => {
    const handler = (e) => {
      if (e.data?.type === '__activate_edit_mode') setEditMode(true);
      else if (e.data?.type === '__deactivate_edit_mode') setEditMode(false);
    };
    window.addEventListener('message', handler);
    window.parent.postMessage({ type: '__edit_mode_available' }, '*');
    return () => window.removeEventListener('message', handler);
  }, []);

  const persist = (patch) => {
    window.parent.postMessage({ type: '__edit_mode_set_keys', edits: patch }, '*');
  };

  const toggleTheme = () => {
    const next = theme === 'dark' ? 'light' : 'dark';
    setTheme(next); persist({ theme: next });
  };

  const nav = (p) => setPage(p);

  return (
    <div>
      <Navbar current={page} onNav={nav} theme={theme} onToggleTheme={toggleTheme} />
      {page === 'home' && <HomePage onNav={nav} />}
      {page === 'profile' && <ProfilePage onNav={nav} />}
      {page === 'show' && <ShowPage onNav={nav} />}
      {page === 'browse' && <BrowsePage onNav={nav} />}
      {page === 'shows' && <ShowsListPage onNav={nav} />}
      {page === 'movies' && <MoviesListPage onNav={nav} />}

      {editMode && (
        <TweaksPanel
          theme={theme} setTheme={(v) => { setTheme(v); persist({ theme: v }); }}
          accentHue={accentHue} setAccentHue={(v) => { setAccentHue(v); persist({ accentHue: v }); }}
          accentChroma={accentChroma} setAccentChroma={(v) => { setAccentChroma(v); persist({ accentChroma: v }); }}
        />
      )}

      <footer style={{ borderTop: '1px solid var(--border-soft)', padding: '28px 0', marginTop: 40, color: 'var(--text-mute)', fontSize: 12 }}>
        <div className="container" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
            <span style={{ color: 'var(--accent)', display: 'inline-flex' }}><DuckMark size={14} /></span>
            <span>QuackTrack · 2026</span>
          </div>
          <div style={{ display: 'flex', gap: 18 }}>
            <span>About</span><span>API</span><span>Terms</span><span>Privacy</span>
          </div>
        </div>
      </footer>
    </div>
  );
}

function TweaksPanel({ theme, setTheme, accentHue, setAccentHue, accentChroma, setAccentChroma }) {
  const presets = [
    { name: 'Amber', hue: 60, chroma: 0.15 },
    { name: 'Rose', hue: 20, chroma: 0.18 },
    { name: 'Teal', hue: 180, chroma: 0.13 },
    { name: 'Violet', hue: 290, chroma: 0.18 },
    { name: 'Lime', hue: 120, chroma: 0.15 },
    { name: 'Sky', hue: 230, chroma: 0.15 },
  ];

  return (
    <div style={{
      position: 'fixed', bottom: 20, right: 20, zIndex: 1000,
      background: 'var(--bg-elev)', border: '1px solid var(--border)',
      borderRadius: 12, padding: 16, width: 280,
      boxShadow: '0 12px 40px rgba(0,0,0,0.45)',
    }}>
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 14 }}>
        <div style={{ fontSize: 13, fontWeight: 600, letterSpacing: '-0.01em' }}>Tweaks</div>
        <div style={{ fontSize: 10, fontFamily: 'var(--font-mono)', color: 'var(--text-mute)' }}>LIVE</div>
      </div>

      {/* Theme */}
      <div style={{ marginBottom: 16 }}>
        <div style={{ fontSize: 11, textTransform: 'uppercase', letterSpacing: '0.08em', color: 'var(--text-mute)', marginBottom: 8 }}>Theme</div>
        <div style={{ display: 'flex', gap: 6 }}>
          {['dark', 'light'].map(t => (
            <button
              key={t}
              onClick={() => setTheme(t)}
              style={{
                flex: 1, padding: '8px 12px', borderRadius: 6,
                fontSize: 12, fontWeight: 500, textTransform: 'capitalize',
                background: theme === t ? 'var(--accent)' : 'var(--bg-card)',
                color: theme === t ? '#1a1409' : 'var(--text-dim)',
                border: `1px solid ${theme === t ? 'var(--accent)' : 'var(--border)'}`,
              }}
            >{t}</button>
          ))}
        </div>
      </div>

      {/* Accent presets */}
      <div style={{ marginBottom: 16 }}>
        <div style={{ fontSize: 11, textTransform: 'uppercase', letterSpacing: '0.08em', color: 'var(--text-mute)', marginBottom: 8 }}>Accent</div>
        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(6, 1fr)', gap: 6 }}>
          {presets.map(p => (
            <button
              key={p.name}
              title={p.name}
              onClick={() => { setAccentHue(p.hue); setAccentChroma(p.chroma); }}
              style={{
                aspectRatio: '1',
                borderRadius: 8,
                background: `oklch(70% ${p.chroma} ${p.hue})`,
                border: accentHue === p.hue ? '2px solid var(--text)' : '2px solid transparent',
                cursor: 'pointer',
              }}
            />
          ))}
        </div>
      </div>

      {/* Hue slider */}
      <div style={{ marginBottom: 12 }}>
        <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: 11, marginBottom: 6 }}>
          <span style={{ color: 'var(--text-mute)', textTransform: 'uppercase', letterSpacing: '0.08em' }}>Hue</span>
          <span style={{ fontFamily: 'var(--font-mono)', color: 'var(--text-dim)' }}>{accentHue}°</span>
        </div>
        <input
          type="range" min="0" max="360" value={accentHue}
          onChange={(e) => setAccentHue(Number(e.target.value))}
          style={{
            width: '100%',
            background: 'linear-gradient(to right, oklch(70% 0.15 0), oklch(70% 0.15 60), oklch(70% 0.15 120), oklch(70% 0.15 180), oklch(70% 0.15 240), oklch(70% 0.15 300), oklch(70% 0.15 360))',
            borderRadius: 4, height: 8, appearance: 'none', cursor: 'pointer',
          }}
        />
      </div>

      {/* Chroma slider */}
      <div>
        <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: 11, marginBottom: 6 }}>
          <span style={{ color: 'var(--text-mute)', textTransform: 'uppercase', letterSpacing: '0.08em' }}>Intensity</span>
          <span style={{ fontFamily: 'var(--font-mono)', color: 'var(--text-dim)' }}>{accentChroma.toFixed(2)}</span>
        </div>
        <input
          type="range" min="0" max="0.3" step="0.01" value={accentChroma}
          onChange={(e) => setAccentChroma(Number(e.target.value))}
          style={{ width: '100%', cursor: 'pointer' }}
        />
      </div>
    </div>
  );
}

ReactDOM.createRoot(document.getElementById('root')).render(<App />);
