# Profile Overview Stats Reference

Captured before removing the stats panels from the live Profile Overview on 2026-05-13.

The chart components and data builders still live in `frontend/src/pages/ProfilePage.tsx` because the dedicated Stats tab uses them:

- `buildGenreBreakdown(entries)`
- `GenreBreakdownChart`
- `buildScoreDistribution(entries)`
- `ScoreDistributionChart`

To restore the old Overview stats panels, add these memoized values back inside `OverviewTab`, after `recentlyCompleted` is derived:

```tsx
const scoreDistribution = useMemo(() => buildScoreDistribution(entries), [entries]);
const genreBreakdown = useMemo(() => buildGenreBreakdown(entries), [entries]);
```

Then add this block after the main library sections inside the `profile-overview-layout` wrapper:

```tsx
<aside style={{ display: 'flex', flexDirection: 'column', gap: 28 }}>
  {genreBreakdown.length > 0 && (
    <section>
      <div className="section-head"><h2>Genre breakdown</h2></div>
      <div className="card" style={{ padding: 20 }}>
        <GenreBreakdownChart genres={genreBreakdown} />
      </div>
    </section>
  )}
  <section>
    <div className="section-head"><h2>Score distribution</h2></div>
    <div className="card" style={{ padding: 20 }}>
      <ScoreDistributionChart buckets={scoreDistribution} />
    </div>
  </section>
</aside>
```

The layout used by the old two-column Overview was:

```css
.profile-overview-layout {
  display: grid;
  grid-template-columns: 2fr 1fr;
  gap: 32px;
  padding-bottom: 80px;
  align-items: start;
}
```
