import { Link } from 'react-router-dom';
import { Seo } from '../seo/Seo';

export function PrivacyPage() {
  return (
    <main className="container page-shell" style={pageStyle}>
      <Seo
        title="Privacy Policy | QuackTrack"
        description="Read the QuackTrack Privacy Policy to learn how we collect, use, and protect your personal information."
        canonicalPath="/privacy"
        type="website"
      />
      <header style={headerStyle}>
        <p style={eyebrowStyle}>Legal</p>
        <h1 style={titleStyle}>Privacy Policy</h1>
        <p style={effectiveStyle}>Effective date: May 10, 2026</p>
        <p style={leadStyle}>
          This policy explains what QuackTrack collects, why it is used, how long it is kept,
          and the choices available to you. For account help, email <a href="mailto:support@quacktrack.tv" style={linkStyle}>support@quacktrack.tv</a>.
          For privacy rights requests, email <a href="mailto:legal@quacktrack.tv" style={linkStyle}>legal@quacktrack.tv</a>.
        </p>
      </header>

      <Section title="Who This Applies To">
        <p style={paragraphStyle}>
          QuackTrack is a global movie and TV tracking service for people who are at least 16 years old.
          Do not create an account if you are under 16. If we learn that an account belongs to someone
          under 16, we will delete it.
        </p>
      </Section>

      <Section title="Information We Collect">
        <BulletList items={[
          'Account data: email address, username, profile bio, account status, role, email verification status, account timestamps, and your 16+ and Terms acceptance timestamps.',
          'Password and verification data: QuackTrack stores password hashes, failed-login and lockout data, password reset token hashes, and email verification token hashes, not your raw password or raw reset/verification tokens.',
          'Profile media: avatar and banner image URLs and the managed Cloudflare R2 objects you upload.',
          'Session and security data: necessary HTTP-only qt_session and qt_csrf cookies, hashed session tokens, IP address, user agent, expiry, last-seen, revocation timestamps, CSRF tokens, and rate-limit signals.',
          'Library and progress data: watched and watchlist statuses, episode and season progress, rewatches, ratings, favorites, dates, and related notes or metadata.',
          'Public and social data: reviews, posts, comments, reactions, follows, public profiles, public collections, and notification records.',
          'Moderation data: reports you submit, reported content references, report reasons, deletion reasons, warnings, restrictions, ban appeal timing, account action notices, and staff audit records.',
          'Recommendation data: generated recommendation cache entries and the signals needed to explain recommendations.',
          'Support communications: email or Discord messages, contact details, and related context you choose to send us.',
          'Preferences: qt-theme in localStorage stores your light or dark theme preference, qt-profile-list-sort:* stores your own profile list sorting preferences, qt-airing-soon-horizon stores your Airing soon range on Home, and qt-install-hint-dismissed stores that you dismissed the Add to Home Screen hint.',
        ]} />
      </Section>

      <Section title="How We Use Information">
        <div style={tableStyle}>
          <PolicyRow purpose="Provide the service" data="Account, profile, library, progress, social, collection, recommendation, and notification data." basis="Contract necessity." />
          <PolicyRow purpose="Secure accounts" data="Password hashes, sessions, IP addresses, user agents, reset tokens, and abuse signals." basis="Legitimate interests and contract necessity." />
          <PolicyRow purpose="Show public content" data="Profiles, reviews, posts, comments, collections, follows, reactions, and SEO/social preview snapshots for public pages." basis="Contract necessity and legitimate interests." />
          <PolicyRow purpose="Send service email" data="Email address and password reset, email verification, moderation, restriction, or account emails sent through Resend." basis="Contract necessity and legitimate interests." />
          <PolicyRow purpose="Moderate and support" data="Reports, report reasons, moderation actions, staff audit records, support messages, and account notices." basis="Legitimate interests, contract necessity, and legal obligation where applicable." />
          <PolicyRow purpose="Meet legal obligations" data="Records needed to respond to lawful requests, enforce Terms, resolve disputes, and handle reports." basis="Legal obligation and legitimate interests." />
        </div>
      </Section>

      <Section title="Cookies, Local Storage, Fonts, And TMDB">
        <p style={paragraphStyle}>
          QuackTrack uses <strong>qt_session</strong> as a necessary HTTP-only session cookie so you can stay signed in.
          QuackTrack uses <strong>qt_csrf</strong> as a necessary HTTP-only CSRF protection cookie for account and write
          actions. QuackTrack also stores <strong>qt-theme</strong> in localStorage so the site remembers your theme
          preference, <strong>qt-profile-list-sort:*</strong> so your own profile list sort preferences persist,
          <strong>qt-airing-soon-horizon</strong> so Home remembers your Airing soon range,
          and <strong>qt-install-hint-dismissed</strong> so the Add to Home Screen hint stays dismissed.
          We do not currently use advertising cookies, analytics cookies, tracking pixels, or non-essential
          tracking.
        </p>
        <p style={paragraphStyle}>
          The site loads Geist and Geist Mono through Bunny Fonts from <strong>fonts.bunny.net</strong>. Bunny states that
          Bunny Fonts does not store personal data or logs and does not use cookies. QuackTrack also uses TMDB APIs and
          TMDB image URLs for movie and TV metadata and artwork, which may cause your browser or our backend to request
          TMDB-hosted resources.
        </p>
      </Section>

      <Section title="Public Pages, Search, And Social Previews">
        <p style={paragraphStyle}>
          Public profiles, reviews, posts, comments, collections, and visible social activity can be viewed by people
          without an account when the relevant route is public. QuackTrack may render and cache public-page snapshots
          through Cloudflare Workers so search engines and social preview crawlers can display accurate titles,
          descriptions, images, and links. Removing or changing public content can take time to disappear from third-party
          search indexes, crawler caches, browser caches, or sites that already linked to it.
        </p>
      </Section>

      <Section title="Service Providers And Disclosures">
        <BulletList items={[
          'Supabase/Postgres stores QuackTrack database records.',
          'Cloudflare Workers helps render and cache public SEO/social preview pages, and Cloudflare R2 stores managed profile media such as uploaded avatars and banners.',
          'Resend sends transactional service email such as password reset, email verification, moderation, restriction, and account messages.',
          'Bunny Fonts serves the Geist and Geist Mono fonts loaded by the frontend.',
          'TMDB provides movie and TV metadata and artwork through its APIs and image service.',
          'Discord provides the optional community/support channel linked from the Contact page if you choose to use it.',
        ]} />
        <p style={paragraphStyle}>
          QuackTrack does not currently sell personal information, share personal information for cross-context behavioral
          advertising, show ads, or use analytics/tracking tools. If that changes, this policy must be updated before those
          features are used.
        </p>
      </Section>

      <Section title="International Transfers">
        <p style={paragraphStyle}>
          QuackTrack and its providers may process information in countries other than where you live. For users in the
          EEA, UK, or Switzerland, this can include transfers outside your region. Where required, transfers should rely on
          an adequacy decision, standard contractual clauses, or another valid transfer mechanism.
        </p>
      </Section>

      <Section title="Retention And Deletion">
        <p style={paragraphStyle}>
          We keep account data while your account is active and keep operational logs, sessions, reset and verification
          tokens, moderation records, and audit records only as long as needed for security, legal, operational, and
          abuse-prevention purposes.
          Specific retention can vary based on account activity, legal requirements, backups, and technical constraints.
        </p>
        <p style={paragraphStyle}>
          You can delete your account from <Link to="/settings/account" style={linkStyle}>Account settings</Link>.
          Account deletion is immediate and does not have a waiting period, grace period, or delayed removal window.
          Deletion hard-deletes your user account and user-owned database rows through database cascades, including
          credentials, sessions, password reset and email verification tokens, library/progress, reviews, posts, comments,
          reactions, follows, notifications, collections, reports tied to your account, and recommendation cache. Managed
          avatar and banner objects are deleted before the account row is removed. Shared catalog metadata and TMDB cache
          records can remain because they are not user-specific after your links are removed. Non-user-owned security,
          moderation, audit, legal, provider log, and backup records may remain as needed to operate the service, enforce
          the Terms, resolve disputes, prevent abuse, or comply with law.
        </p>
      </Section>

      <Section title="Your Rights">
        <p style={paragraphStyle}>
          You can download a copy of your data at any time from{' '}
          <Link to="/settings/account" style={linkStyle}>Account settings</Link>. When you import from another service,
          your file is read in your browser and only the titles, ratings, dates, and watch progress in it are sent to us.
        </p>
        <p style={paragraphStyle}>
          Depending on where you live, you may have rights to access, correct, delete, export, restrict, or object to the
          processing of your personal information. You may also have the right to withdraw consent where processing is based
          on consent, and to complain to your local data protection authority. To make a request, email
          {' '}<a href="mailto:legal@quacktrack.tv" style={linkStyle}>legal@quacktrack.tv</a>.
        </p>
      </Section>

      <Section title="Changes">
        <p style={paragraphStyle}>
          We may update this policy as QuackTrack changes. If a change materially affects how your information is handled,
          we will provide a reasonable notice in the product or by email when appropriate.
        </p>
      </Section>
    </main>
  );
}

function Section({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section style={sectionStyle}>
      <h2 style={sectionTitleStyle}>{title}</h2>
      <div style={{ display: 'grid', gap: 12 }}>{children}</div>
    </section>
  );
}

function BulletList({ items }: { items: string[] }) {
  return (
    <ul style={listStyle}>
      {items.map((item) => (
        <li key={item}>{item}</li>
      ))}
    </ul>
  );
}

function PolicyRow({ purpose, data, basis }: { purpose: string; data: string; basis: string }) {
  return (
    <div style={rowStyle}>
      <div>
        <strong>{purpose}</strong>
        <p style={rowTextStyle}>{data}</p>
      </div>
      <div style={basisStyle}>{basis}</div>
    </div>
  );
}

const pageStyle: React.CSSProperties = {
  maxWidth: 900,
};

const headerStyle: React.CSSProperties = {
  marginBottom: 34,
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

const effectiveStyle: React.CSSProperties = {
  margin: '10px 0 0',
  color: 'var(--text-mute)',
  fontSize: 13,
};

const leadStyle: React.CSSProperties = {
  maxWidth: 760,
  margin: '16px 0 0',
  color: 'var(--text-dim)',
  fontSize: 15,
  lineHeight: 1.65,
};

const sectionStyle: React.CSSProperties = {
  marginTop: 30,
};

const sectionTitleStyle: React.CSSProperties = {
  margin: 0,
  marginBottom: 12,
  fontSize: 20,
};

const paragraphStyle: React.CSSProperties = {
  margin: 0,
  color: 'var(--text-dim)',
  fontSize: 14,
  lineHeight: 1.7,
};

const listStyle: React.CSSProperties = {
  margin: 0,
  paddingLeft: 20,
  color: 'var(--text-dim)',
  fontSize: 14,
  lineHeight: 1.7,
};

const linkStyle: React.CSSProperties = {
  color: 'var(--accent)',
  fontWeight: 600,
};

const tableStyle: React.CSSProperties = {
  display: 'grid',
  gap: 10,
};

const rowStyle: React.CSSProperties = {
  display: 'grid',
  gridTemplateColumns: 'minmax(0, 1fr) minmax(180px, 0.55fr)',
  gap: 14,
  padding: '14px 0',
  borderBottom: '1px solid var(--border-soft)',
};

const rowTextStyle: React.CSSProperties = {
  ...paragraphStyle,
  marginTop: 4,
};

const basisStyle: React.CSSProperties = {
  color: 'var(--text-dim)',
  fontSize: 13,
  lineHeight: 1.5,
};
