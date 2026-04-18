import type { NavFn } from '../types';
import { ShowListTab } from './ProfilePage';

interface Props {
  onNav: NavFn;
}

export function ShowsListPage({ onNav }: Props) {
  return (
    <div className="container" style={{ paddingTop: 32, paddingBottom: 80 }}>
      <div style={{ marginBottom: 24 }}>
        <h1 style={{ margin: 0, fontSize: 28, fontWeight: 700, letterSpacing: '-0.02em' }}>Shows List</h1>
        <p style={{ margin: '6px 0 0', color: 'var(--text-dim)', fontSize: 14 }}>
          Every TV series you're tracking.
        </p>
      </div>
      <ShowListTab onNav={onNav} />
    </div>
  );
}

export function MoviesListPage({ onNav }: Props) {
  return (
    <div className="container" style={{ paddingTop: 32, paddingBottom: 80 }}>
      <div style={{ marginBottom: 24 }}>
        <h1 style={{ margin: 0, fontSize: 28, fontWeight: 700, letterSpacing: '-0.02em' }}>Movies List</h1>
        <p style={{ margin: '6px 0 0', color: 'var(--text-dim)', fontSize: 14 }}>
          Every film you've watched, rated, or saved for later.
        </p>
      </div>
      <ShowListTab onNav={onNav} moviesOnly />
    </div>
  );
}
