import { Seo } from '../seo/Seo';

export function AboutPage() {
  return (
    <main className="container page-shell" style={pageStyle}>
      <Seo
        title="About Us | QuackTrack"
        description="Learn more about QuackTrack, our mission, and the features we offer for tracking movies and TV shows."
        canonicalPath="/about"
        type="website"
      />
      <section style={heroStyle}>
        <p style={eyebrowStyle}>About</p>
        <h1 style={titleStyle}>About QuackTrack</h1>
        <p style={leadStyle}>
          QuackTrack helps you keep a clear record of the shows and movies you watch, want to watch,
          rate, review, rewatch, and collect.
        </p>
      </section>

      <section style={sectionStyle}>
        <h2 style={sectionTitleStyle}>What QuackTrack Does</h2>
        <div style={gridStyle}>
          <Feature title="Track progress" body="Save show and movie statuses, episode progress, rewatches, scores, favorites, and completed dates." />
          <Feature title="Share opinions" body="Write reviews for movies, shows, seasons, and episodes, then vote on reviews from other users." />
          <Feature title="Use collections" body="Group titles into personal collections with names, descriptions, ordering, and public collection pages." />
          <Feature title="Follow people" body="Use profiles, follows, feeds, comments, likes, and notifications to keep up with other viewers." />
          <Feature title="Find ideas" body="Browse catalog data and personalized recommendations based on your watch history and people you follow." />
          <Feature title="Keep your profile yours" body="Edit your bio, avatar, and banner, and delete your account when you want your user data removed." />
        </div>
      </section>

      <section style={sectionStyle}>
        <h2 style={sectionTitleStyle}>Catalog Data</h2>
        <p style={paragraphStyle}>
          QuackTrack uses TMDB and the TMDB APIs for movie and TV metadata and images, but is not
          endorsed, certified, or otherwise approved by TMDB. User-created library entries, progress,
          posts, reviews, comments, collections, follows, votes, and profile content are QuackTrack data.
        </p>
      </section>
    </main>
  );
}

function Feature({ title, body }: { title: string; body: string }) {
  return (
    <article className="card" style={{ padding: 18 }}>
      <h3 style={{ margin: 0, marginBottom: 8, fontSize: 15 }}>{title}</h3>
      <p style={{ margin: 0, color: 'var(--text-dim)', fontSize: 13, lineHeight: 1.55 }}>{body}</p>
    </article>
  );
}

const pageStyle: React.CSSProperties = {
  maxWidth: 980,
};

const heroStyle: React.CSSProperties = {
  marginBottom: 36,
};

const eyebrowStyle: React.CSSProperties = {
  margin: 0,
  marginBottom: 8,
  color: 'var(--accent)',
  fontSize: 12,
  fontWeight: 700,
  textTransform: 'uppercase',
  letterSpacing: 0,
};

const titleStyle: React.CSSProperties = {
  margin: 0,
  fontSize: 34,
  lineHeight: 1.1,
};

const leadStyle: React.CSSProperties = {
  maxWidth: 720,
  margin: '14px 0 0',
  color: 'var(--text-dim)',
  fontSize: 16,
  lineHeight: 1.65,
};

const sectionStyle: React.CSSProperties = {
  marginTop: 32,
};

const sectionTitleStyle: React.CSSProperties = {
  margin: 0,
  marginBottom: 14,
  fontSize: 20,
};

const paragraphStyle: React.CSSProperties = {
  margin: 0,
  color: 'var(--text-dim)',
  fontSize: 14,
  lineHeight: 1.7,
};

const gridStyle: React.CSSProperties = {
  display: 'grid',
  gridTemplateColumns: 'repeat(auto-fit, minmax(240px, 1fr))',
  gap: 14,
};
