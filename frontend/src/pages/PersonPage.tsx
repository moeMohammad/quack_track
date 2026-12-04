import { useEffect } from 'react';
import { Link, useLocation, useNavigate, useParams } from 'react-router-dom';
import { CatalogPosterCard } from '../components/CatalogPosterCard';
import { usePersonDetail } from '../catalog/queryHooks';
import { getPersonHref, personProfileImageAlt, tmdbImageDimensions, tmdbImageUrl } from '../catalog/utils';
import { posterHatch } from '../utils';
import { Seo } from '../seo/Seo';
import { NOINDEX_ROBOTS } from '../seo/robots';
import { parseIdSlug } from '../routing/seoUrls';

export function PersonPage() {
  const params = useParams();
  const location = useLocation();
  const navigate = useNavigate();
  const parsedPersonSlug = parseIdSlug(params.personId);
  const personId = parsedPersonSlug?.id ?? null;
  const personQuery = usePersonDetail(personId);
  const person = personQuery.data;
  const profileUrl = tmdbImageUrl(person?.profilePath, 'w500');
  const profileDimensions = tmdbImageDimensions('w500', 'profile');
  const canonicalPath = person ? getPersonHref(person.id, person.name) : null;

  useEffect(() => {
    if (!canonicalPath) {
      return;
    }
    const current = `${location.pathname}${location.search}${location.hash}`;
    const canonical = `${canonicalPath}${location.search}${location.hash}`;
    if (current !== canonical) {
      navigate(canonical, { replace: true });
    }
  }, [canonicalPath, location.hash, location.pathname, location.search, navigate]);

  if (!personId) {
    return <PersonState title="That person page doesn't exist." description="Try the search bar to jump to a real TMDB person result." robots="noindex,noarchive" />;
  }

  if (personQuery.isLoading) {
    return <PersonState title="Loading person profile…" description="Pulling biography and credits from TMDB." />;
  }

  if (personQuery.isError || !person || !canonicalPath) {
    return (
      <PersonState
        title="We couldn't load that person."
        description="The TMDB request failed before we could render their profile."
        robots="noindex,noarchive"
      />
    );
  }

  return (
    <main className="container page-shell">
      <Seo
        title={`${person.name} - Credits & Biography | QuackTrack`}
        description={person.biography}
        canonicalPath={canonicalPath}
        imageUrl={profileUrl}
        robots={NOINDEX_ROBOTS}
        type="article"
      />
      <section className="card" style={{ padding: 24, marginBottom: 28 }}>
        <div className="person-layout">
          <div
            style={{
              aspectRatio: '2 / 3',
              borderRadius: 14,
              overflow: 'hidden',
              background: 'var(--bg-hover)',
              ...(!profileUrl ? posterHatch(24) : {}),
            }}
          >
            {profileUrl ? (
              <img
                src={profileUrl}
                alt={personProfileImageAlt(person.name)}
                width={profileDimensions.width}
                height={profileDimensions.height}
                loading="eager"
                fetchPriority="high"
                decoding="async"
                style={{ width: '100%', height: '100%', objectFit: 'cover', display: 'block' }}
              />
            ) : null}
          </div>

          <div>
            <div style={{ display: 'flex', alignItems: 'center', gap: 10, marginBottom: 10, flexWrap: 'wrap' }}>
              <span className="pill pill-accent">Person</span>
              {person.knownForDepartment && <span className="pill">{person.knownForDepartment}</span>}
            </div>

            <h1 style={{ margin: 0, fontSize: 40, letterSpacing: '-0.03em', lineHeight: 1.05 }}>{person.name}</h1>
            <p style={{ margin: '16px 0 0', color: 'var(--text)', lineHeight: 1.75, textWrap: 'pretty', maxWidth: 720 }}>
              {person.biography || 'TMDB has not provided a biography for this person yet.'}
            </p>
          </div>
        </div>
      </section>

      <section>
        <div className="section-head">
          <h2>Known Credits</h2>
          <Link to="/browse" className="more">
            Back to browse
          </Link>
        </div>

        {person.combinedCredits.length === 0 ? (
          <div className="card" style={{ padding: 20, color: 'var(--text-dim)' }}>
            TMDB returned the profile, but there aren't any combined credits to render yet.
          </div>
        ) : (
          <div className="person-credit-grid">
            {person.combinedCredits.map((credit) => (
              <CatalogPosterCard key={`${credit.mediaType}-${credit.id}`} media={credit} />
            ))}
          </div>
        )}
      </section>
    </main>
  );
}

function PersonState({ title, description, robots }: { title: string; description: string; robots?: string }) {
  return (
    <div className="container page-shell">
      {robots && <Seo title={`${title} | QuackTrack`} robots={robots} />}
      <div className="card" style={{ padding: 28, maxWidth: 640, margin: '0 auto', textAlign: 'center' }}>
        <h1 style={{ margin: 0, fontSize: 28, letterSpacing: '-0.02em' }}>{title}</h1>
        <p style={{ margin: '10px 0 0', color: 'var(--text-dim)', lineHeight: 1.6 }}>{description}</p>
      </div>
    </div>
  );
}
