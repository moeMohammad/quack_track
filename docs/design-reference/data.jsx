// Shared data + utilities for QuackTrack

const QT_DATA = {
  user: {
    name: 'ducktective',
    handle: '@ducktective',
    avatar: 'DT',
    banner: 'banner-forest',
    bio: 'TV obsessive. Currently drowning in prestige dramas and reality cooking shows.',
    joined: 'Joined March 2024',
    stats: {
      watching: 12,
      completed: 184,
      planning: 47,
      episodes: 2318,
      daysWatched: 73.4,
      meanScore: 7.8,
    },
  },
  shows: [
    { id: 1, title: 'The Quiet Hour', year: 2024, type: 'TV', seasons: 2, episodes: 16, progress: 14, total: 16, score: 9.2, status: 'watching', genres: ['Drama', 'Mystery'], hue: 28, label: 'poster // S2 finale' },
    { id: 2, title: 'Northwind', year: 2025, type: 'TV', seasons: 1, episodes: 8, progress: 6, total: 8, score: 8.4, status: 'watching', genres: ['Sci-Fi', 'Thriller'], hue: 210, label: 'poster // cold open' },
    { id: 3, title: 'Parlor Tricks', year: 2023, type: 'TV', seasons: 3, episodes: 30, progress: 30, total: 30, score: 8.9, status: 'completed', genres: ['Comedy'], hue: 340, label: 'poster // ensemble' },
    { id: 4, title: 'Undertow', year: 2024, type: 'Movie', seasons: 0, episodes: 1, progress: 1, total: 1, score: 7.6, status: 'completed', genres: ['Drama'], hue: 195, label: 'poster // one-sheet' },
    { id: 5, title: 'Lantern Road', year: 2024, type: 'TV', seasons: 1, episodes: 10, progress: 10, total: 10, score: 9.0, status: 'completed', genres: ['Drama', 'Historical'], hue: 14, label: 'poster // lantern light' },
    { id: 6, title: 'Vessel', year: 2025, type: 'TV', seasons: 1, episodes: 6, progress: 2, total: 6, score: 0, status: 'watching', genres: ['Sci-Fi'], hue: 260, label: 'poster // orbital' },
    { id: 7, title: 'Harbor & Stone', year: 2022, type: 'TV', seasons: 4, episodes: 40, progress: 40, total: 40, score: 9.5, status: 'completed', genres: ['Drama', 'Crime'], hue: 220, label: 'poster // all 4 seasons' },
    { id: 8, title: 'Postcards', year: 2025, type: 'TV', seasons: 1, episodes: 8, progress: 0, total: 8, score: 0, status: 'planning', genres: ['Comedy', 'Romance'], hue: 320, label: 'poster // pastel' },
    { id: 9, title: 'The Understudy', year: 2024, type: 'TV', seasons: 1, episodes: 10, progress: 0, total: 10, score: 0, status: 'planning', genres: ['Drama', 'Thriller'], hue: 40, label: 'poster // stage light' },
    { id: 10, title: 'Gravelight', year: 2023, type: 'TV', seasons: 2, episodes: 20, progress: 7, total: 20, score: 0, status: 'paused', genres: ['Fantasy'], hue: 170, label: 'poster // moss' },
    { id: 11, title: 'Soft Drinks', year: 2022, type: 'TV', seasons: 1, episodes: 10, progress: 3, total: 10, score: 5.0, status: 'dropped', genres: ['Comedy'], hue: 50, label: 'poster // neon' },
    { id: 12, title: 'Field Notes', year: 2025, type: 'TV', seasons: 1, episodes: 12, progress: 0, total: 12, score: 0, status: 'planning', genres: ['Documentary'], hue: 95, label: 'poster // field' },
    { id: 13, title: 'Catalina', year: 2025, type: 'Movie', seasons: 0, episodes: 1, progress: 0, total: 1, score: 0, status: 'planning', genres: ['Romance'], hue: 355, label: 'poster // seaside' },
    { id: 14, title: 'The Last Courier', year: 2024, type: 'Movie', seasons: 0, episodes: 1, progress: 1, total: 1, score: 8.1, status: 'completed', genres: ['Action'], hue: 5, label: 'poster // one-sheet' },
    { id: 15, title: 'Greywater', year: 2024, type: 'TV', seasons: 1, episodes: 8, progress: 8, total: 8, score: 8.7, status: 'completed', genres: ['Mystery'], hue: 230, label: 'poster // fog' },
    { id: 16, title: 'Kiln', year: 2025, type: 'TV', seasons: 1, episodes: 6, progress: 1, total: 6, score: 0, status: 'watching', genres: ['Drama'], hue: 20, label: 'poster // firelight' },
  ],
  activity: [
    { id: 1, user: 'mallard_m', avatar: 'MM', avatarHue: 28, action: 'Watched Episode 14 of', target: 'The Quiet Hour', showId: 1, time: '2h', likes: 8, replies: 2 },
    { id: 2, user: 'pondwater', avatar: 'PW', avatarHue: 195, action: 'Completed', target: 'Harbor & Stone', detail: '10/10', showId: 7, time: '4h', likes: 24, replies: 6, review: 'Four seasons of near-perfect television. The finale earns every minute of runtime. A career-best for the entire ensemble.' },
    { id: 3, user: 'drake.avg', avatar: 'DA', avatarHue: 340, action: 'Plans to Watch', target: 'Postcards', showId: 8, time: '6h', likes: 3, replies: 0 },
    { id: 4, user: 'teal_wing', avatar: 'TW', avatarHue: 170, action: 'Completed', target: 'Lantern Road', detail: '10/10', showId: 5, time: '8h', likes: 41, replies: 12, review: 'Quiet, patient, and devastating. The lantern scene in episode 7 is the best TV moment of the year.' },
    { id: 5, user: 'quackington', avatar: 'QN', avatarHue: 50, action: 'Watched Episode 6 of', target: 'Northwind', showId: 2, time: '1d', likes: 12, replies: 1 },
    { id: 6, user: 'feather', avatar: 'FE', avatarHue: 260, action: 'Dropped', target: 'Soft Drinks', detail: 'at episode 3', showId: 11, time: '1d', likes: 6, replies: 4 },
    { id: 7, user: 'mallard_m', avatar: 'MM', avatarHue: 28, action: 'Rated', target: 'Undertow', detail: '8/10', showId: 4, time: '2d', likes: 15, replies: 3 },
    { id: 8, user: 'reedbed', avatar: 'RB', avatarHue: 95, action: 'Started Watching', target: 'Kiln', showId: 16, time: '2d', likes: 2, replies: 0 },
  ],
  airing: [
    { id: 1, title: 'The Quiet Hour', ep: 15, time: '2d 4h', hue: 28 },
    { id: 2, title: 'Northwind', ep: 7, time: '5d 11h', hue: 210 },
    { id: 3, title: 'Vessel', ep: 3, time: '6d 2h', hue: 260 },
    { id: 4, title: 'Kiln', ep: 2, time: '1w 1d', hue: 20 },
  ],
  trending: [
    { id: 101, title: 'The Quiet Hour', members: '184k', score: 89, hue: 28 },
    { id: 102, title: 'Northwind', members: '92k', score: 84, hue: 210 },
    { id: 103, title: 'Lantern Road', members: '210k', score: 92, hue: 14 },
    { id: 104, title: 'Harbor & Stone', members: '412k', score: 95, hue: 220 },
    { id: 105, title: 'Vessel', members: '44k', score: 78, hue: 260 },
    { id: 106, title: 'Greywater', members: '130k', score: 87, hue: 230 },
  ],
};

// Detail for the show detail page
const QT_SHOW_DETAIL = {
  id: 1,
  title: 'The Quiet Hour',
  originalTitle: 'The Quiet Hour',
  year: 2024,
  type: 'TV Series',
  status: 'Airing',
  format: 'TV',
  source: 'Original',
  episodes: 16,
  seasons: 2,
  duration: '52 min',
  studio: 'Fieldline Pictures',
  network: 'Lumen+',
  country: 'USA',
  rated: 'TV-MA',
  score: 89,
  users: 184320,
  popularity: 2,
  favorites: 12840,
  ranked: 14,
  hue: 28,
  synopsis: 'Every night at 3:00 AM, for exactly sixty minutes, the small town of Ashridge forgets itself. Phones die, clocks stop, memory fails. When a retired detective starts waking up inside the hour, she realizes she may be the only person who can remember what the town is trying to bury.',
  genres: ['Drama', 'Mystery', 'Supernatural'],
  tags: ['Small Town', 'Amnesia', 'Slow Burn', 'Ensemble Cast', 'Female Lead', 'Unreliable Memory'],
  cast: [
    { name: 'Elaine Vosse', role: 'Det. Marin Cole', hue: 28 },
    { name: 'Jude Okafor', role: 'Samuel Reyes', hue: 195 },
    { name: 'Priya Ansari', role: 'Mayor Hollis', hue: 340 },
    { name: 'Tobin Reeve', role: 'Father Aldo', hue: 220 },
    { name: 'Mina Park', role: 'June Cole', hue: 50 },
    { name: 'Carlos Vega', role: 'Sheriff Dix', hue: 170 },
  ],
  seasonsData: [
    {
      n: 1,
      episodes: [
        { n: 1, title: 'The Clocks Stop', date: 'Sep 12, 2024', runtime: 58, rating: 8.4, watched: true },
        { n: 2, title: 'Waking in the Hour', date: 'Sep 19, 2024', runtime: 51, rating: 8.1, watched: true },
        { n: 3, title: 'Candles for Ashridge', date: 'Sep 26, 2024', runtime: 52, rating: 8.6, watched: true },
        { n: 4, title: 'The Fifth House', date: 'Oct 3, 2024', runtime: 54, rating: 8.9, watched: true },
        { n: 5, title: 'What June Saw', date: 'Oct 10, 2024', runtime: 50, rating: 9.1, watched: true },
        { n: 6, title: 'Index of Sins', date: 'Oct 17, 2024', runtime: 55, rating: 8.7, watched: true },
        { n: 7, title: 'The Long Night', date: 'Oct 24, 2024', runtime: 60, rating: 9.3, watched: true },
        { n: 8, title: 'Reveille', date: 'Oct 31, 2024', runtime: 62, rating: 9.0, watched: true },
      ],
    },
    {
      n: 2,
      episodes: [
        { n: 1, title: 'A Second Hour', date: 'Feb 6, 2026', runtime: 56, rating: 8.7, watched: true },
        { n: 2, title: 'The Witness Wall', date: 'Feb 13, 2026', runtime: 52, rating: 8.8, watched: true },
        { n: 3, title: 'Parish Records', date: 'Feb 20, 2026', runtime: 50, rating: 8.5, watched: true },
        { n: 4, title: 'Marin Alone', date: 'Feb 27, 2026', runtime: 55, rating: 9.2, watched: true },
        { n: 5, title: 'The Bell', date: 'Mar 6, 2026', runtime: 54, rating: 8.9, watched: true },
        { n: 6, title: 'Gone by Morning', date: 'Mar 13, 2026', runtime: 58, rating: 9.0, watched: true },
        { n: 7, title: 'Index of Mercies', date: 'Mar 20, 2026', runtime: 56, rating: 0, watched: false },
        { n: 8, title: 'Last Quiet Hour', date: 'Mar 27, 2026', runtime: 62, rating: 0, watched: false },
      ],
    },
  ],
  reviews: [
    { user: 'mallard_m', avatar: 'MM', hue: 28, score: 9, time: '3d ago', likes: 42, text: 'The patience of this show is what sells it. Four episodes go by before you realize how deep you are.' },
    { user: 'teal_wing', avatar: 'TW', hue: 170, score: 10, time: '1w ago', likes: 128, text: 'Vosse is giving the performance of her career. The way episode 5 reframes the first four is quietly brilliant.' },
    { user: 'drake.avg', avatar: 'DA', hue: 340, score: 8, time: '2w ago', likes: 17, text: 'Season 2 is tightening up nicely. The mystery box is still intact without feeling like a con.' },
  ],
};

// Poster backdrop generator — no external images, stable per hue/id
function posterStyle(hue, shade = 35) {
  return { background: `oklch(${shade}% 0.06 ${hue})` };
}

function posterHatch(hue) {
  return { background: `oklch(32% 0.05 ${hue})` };
}

// Duck SVG logomark
function DuckMark({ size = 22, color = 'currentColor' }) {
  return (
    <svg width={size} height={size} viewBox="0 0 32 32" fill="none" xmlns="http://www.w3.org/2000/svg" style={{ flexShrink: 0 }}>
      <ellipse cx="17" cy="22" rx="11" ry="6" fill={color} />
      <circle cx="11" cy="11" r="6.5" fill={color} />
      <path d="M16 10.5h6.5c0.9 0 1.3 1 0.7 1.7l-1.3 1.5c-0.5 0.6-1.2 0.9-1.9 0.9H16V10.5z" fill="#f5a623" />
      <circle cx="12" cy="9.5" r="1.3" fill="#ffffff" />
      <circle cx="12.2" cy="9.6" r="0.7" fill="#0f1419" />
    </svg>
  );
}

Object.assign(window, { QT_DATA, QT_SHOW_DETAIL, posterStyle, posterHatch, DuckMark });
