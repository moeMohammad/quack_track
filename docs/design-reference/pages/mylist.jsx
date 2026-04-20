// Reference to ShowListTab from profile.jsx (loaded globally)

function ShowsListPage({ onNav }) {
  return (
    <div className="container" style={{ paddingTop: 32, paddingBottom: 80 }}>
      <div style={{ marginBottom: 24 }}>
        <h1 style={{ margin: 0, fontSize: 28, fontWeight: 700, letterSpacing: '-0.02em' }}>Shows List</h1>
        <p style={{ margin: '6px 0 0', color: 'var(--text-dim)', fontSize: 14 }}>Every TV series you're tracking.</p>
      </div>
      <ShowListTab onNav={onNav} />
    </div>
  );
}

function MoviesListPage({ onNav }) {
  return (
    <div className="container" style={{ paddingTop: 32, paddingBottom: 80 }}>
      <div style={{ marginBottom: 24 }}>
        <h1 style={{ margin: 0, fontSize: 28, fontWeight: 700, letterSpacing: '-0.02em' }}>Movies List</h1>
        <p style={{ margin: '6px 0 0', color: 'var(--text-dim)', fontSize: 14 }}>Every film you've watched, rated, or saved for later.</p>
      </div>
      <ShowListTab onNav={onNav} moviesOnly />
    </div>
  );
}

Object.assign(window, { ShowsListPage, MoviesListPage });
