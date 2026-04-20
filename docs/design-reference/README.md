# Design Reference

Original placeholder prototype (static JSX + HTML). Kept as a visual reference for features not yet implemented in the live frontend.

- `QuackTrack.html` — entry page for the prototype
- `styles.css` — shared styles
- `app.jsx` — top-level app shell
- `components.jsx` — shared UI components (Avatar, poster helpers, etc.)
- `data.jsx` — demo data fixtures
- `pages/` — per-page designs: `home`, `browse`, `mylist`, `profile`, `show`

Useful patterns to port when backends exist:

- `pages/home.jsx` — activity feed + "Airing soon" / "In progress" sidebar, and the `ActivityCard` design
- `pages/show.jsx` — show detail layout
- `pages/mylist.jsx` — list view
- `pages/profile.jsx` — profile layout
- `pages/browse.jsx` — browse/catalog grid
