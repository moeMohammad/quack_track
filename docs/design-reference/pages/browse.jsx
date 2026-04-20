// BrowsePage — trending, seasonal, categories

function BrowsePage({ onNav }) {
  const [genre, setGenre] = React.useState('All');
  const genres = ['All', 'Drama', 'Mystery', 'Sci-Fi', 'Comedy', 'Thriller', 'Crime', 'Documentary', 'Romance', 'Fantasy'];

  const trending = QT_DATA.trending;
  const airing = QT_DATA.shows.filter(s => s.status === 'watching' || s.status === 'planning').slice(0, 6);
  const topRated = [...QT_DATA.shows].sort((a, b) => b.score - a.score).slice(0, 6);
  const upcoming = QT_DATA.shows.filter(s => s.year === 2025).slice(0, 6);

  return (
    <div className="container" style={{ paddingTop: 32, paddingBottom: 80 }}>
      {/* Hero banner */}
      <div className="card" style={{
        padding: 32,
        marginBottom: 40,
      }}>
        <div style={{ maxWidth: 560 }}>
          <div className="pill pill-accent" style={{ marginBottom: 14 }}>Spring 2026 · Now Airing</div>
          <h1 style={{ margin: 0, fontSize: 38, fontWeight: 700, letterSpacing: '-0.02em', lineHeight: 1.1, textWrap: 'balance' }}>
            The shows everyone's tracking this season.
          </h1>
          <p style={{ marginTop: 12, fontSize: 14, color: 'var(--text-dim)', lineHeight: 1.6, textWrap: 'pretty' }}>
            Browse what's airing now, catch up on this year's breakouts, or dig through a 40-year archive. Your watchlist is waiting.
          </p>
          <div style={{ display: 'flex', gap: 10, marginTop: 20 }}>
            <button className="btn btn-primary">Explore seasonal</button>
            <button className="btn">Surprise me</button>
          </div>
        </div>
      </div>

      {/* Genre filter */}
      <div style={{ display: 'flex', gap: 6, marginBottom: 36, flexWrap: 'wrap' }}>
        {genres.map(g => (
          <button
            key={g}
            onClick={() => setGenre(g)}
            style={{
              padding: '7px 14px',
              fontSize: 12,
              fontWeight: 500,
              borderRadius: 999,
              background: genre === g ? 'var(--accent)' : 'var(--bg-card)',
              color: genre === g ? '#1a1409' : 'var(--text-dim)',
              border: `1px solid ${genre === g ? 'var(--accent)' : 'var(--border-soft)'}`,
            }}
          >
            {g}
          </button>
        ))}
      </div>

      {/* Trending */}
      <section style={{ marginBottom: 48 }}>
        <div className="section-head">
          <h2>Trending now</h2>
          <a href="#" className="more">See all</a>
        </div>
        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(6, 1fr)', gap: 14 }}>
          {trending.map((t, i) => {
            const show = { ...t, label: `poster // ${t.title.toLowerCase()}`, total: 1, progress: 0 };
            return (
              <div key={t.id} style={{ position: 'relative' }}>
                <Poster show={show} onClick={() => onNav('show')} showTitle />
                <div style={{
                  position: 'absolute', top: 6, left: 6,
                  background: 'rgba(0,0,0,0.75)', backdropFilter: 'blur(8px)',
                  padding: '3px 7px', borderRadius: 4,
                  fontFamily: 'var(--font-mono)', fontSize: 10, fontWeight: 600,
                  color: 'var(--accent)',
                }}>#{i + 1}</div>
              </div>
            );
          })}
        </div>
      </section>

      {/* Two column */}
      <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 32, marginBottom: 48 }}>
        <section>
          <div className="section-head"><h2>Top rated</h2></div>
          <div className="card" style={{ padding: 10, display: 'flex', flexDirection: 'column' }}>
            {topRated.map((s, i) => (
              <div
                key={s.id}
                onClick={() => onNav('show')}
                style={{
                  display: 'flex', alignItems: 'center', gap: 12,
                  padding: 10, borderRadius: 8, cursor: 'pointer',
                }}
                onMouseEnter={(e) => e.currentTarget.style.background = 'var(--bg-hover)'}
                onMouseLeave={(e) => e.currentTarget.style.background = 'transparent'}
              >
                <div style={{ width: 22, textAlign: 'center', fontFamily: 'var(--font-mono)', fontSize: 13, color: 'var(--text-mute)', fontWeight: 600 }}>
                  {i + 1}
                </div>
                <div style={{ width: 40, height: 58, borderRadius: 4, flexShrink: 0, ...posterHatch(s.hue) }} />
                <div style={{ flex: 1, minWidth: 0 }}>
                  <div style={{ fontSize: 13, fontWeight: 500 }}>{s.title}</div>
                  <div style={{ fontSize: 11, color: 'var(--text-dim)', marginTop: 2 }}>{s.type} · {s.year} · {s.genres.join(', ')}</div>
                </div>
                <div style={{ fontSize: 14, fontWeight: 600, color: 'var(--accent)', fontFamily: 'var(--font-mono)' }}>{s.score.toFixed(1)}</div>
              </div>
            ))}
          </div>
        </section>

        <section>
          <div className="section-head"><h2>Recently added</h2></div>
          <div className="card" style={{ padding: 10, display: 'flex', flexDirection: 'column' }}>
            {upcoming.map(s => (
              <div
                key={s.id}
                onClick={() => onNav('show')}
                style={{
                  display: 'flex', alignItems: 'center', gap: 12,
                  padding: 10, borderRadius: 8, cursor: 'pointer',
                }}
                onMouseEnter={(e) => e.currentTarget.style.background = 'var(--bg-hover)'}
                onMouseLeave={(e) => e.currentTarget.style.background = 'transparent'}
              >
                <div style={{ width: 40, height: 58, borderRadius: 4, flexShrink: 0, ...posterHatch(s.hue) }} />
                <div style={{ flex: 1, minWidth: 0 }}>
                  <div style={{ fontSize: 13, fontWeight: 500 }}>{s.title}</div>
                  <div style={{ fontSize: 11, color: 'var(--text-dim)', marginTop: 2 }}>{s.type} · {s.year}</div>
                </div>
                <button className="btn" style={{ padding: '5px 10px', fontSize: 11 }}>+ List</button>
              </div>
            ))}
          </div>
        </section>
      </div>

      {/* Seasonal calendar */}
      <section>
        <div className="section-head">
          <h2>Seasonal calendar · Spring 2026</h2>
          <a href="#" className="more">View calendar</a>
        </div>
        <div className="card" style={{ padding: 20 }}>
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(7, 1fr)', gap: 0 }}>
            {['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'].map(day => (
              <div key={day} style={{ fontSize: 11, fontWeight: 500, color: 'var(--text-mute)', letterSpacing: '0.08em', textTransform: 'uppercase', padding: '0 10px 12px', borderBottom: '1px solid var(--border-soft)' }}>
                {day}
              </div>
            ))}
            {['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'].map((day, i) => {
              const dayShows = QT_DATA.shows.slice(i * 2, i * 2 + 2).filter(s => s.status === 'watching' || s.year === 2025);
              return (
                <div key={i} style={{ padding: '12px 10px', borderRight: i < 6 ? '1px solid var(--border-soft)' : 'none', minHeight: 140, display: 'flex', flexDirection: 'column', gap: 8 }}>
                  {dayShows.map(s => (
                    <div key={s.id} onClick={() => onNav('show')} style={{ display: 'flex', gap: 8, cursor: 'pointer', alignItems: 'center' }}>
                      <div style={{ width: 22, height: 32, borderRadius: 3, flexShrink: 0, ...posterHatch(s.hue) }} />
                      <div style={{ minWidth: 0 }}>
                        <div style={{ fontSize: 11, fontWeight: 500, whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' }}>{s.title}</div>
                        <div style={{ fontSize: 10, color: 'var(--text-mute)', fontFamily: 'var(--font-mono)' }}>Ep {s.progress + 1}</div>
                      </div>
                    </div>
                  ))}
                </div>
              );
            })}
          </div>
        </div>
      </section>
    </div>
  );
}

Object.assign(window, { BrowsePage });
