import { Seo } from '../seo/Seo';

export function TermsPage() {
  return (
    <main className="container page-shell" style={pageStyle}>
      <Seo
        title="Terms of Service | QuackTrack"
        description="Read the QuackTrack Terms of Service to understand the rules and guidelines for using our platform."
        canonicalPath="/terms"
        type="website"
      />
      <header style={headerStyle}>
        <p style={eyebrowStyle}>Legal</p>
        <h1 style={titleStyle}>Terms of Service</h1>
        <p style={effectiveStyle}>Effective date: May 10, 2026</p>
        <p style={leadStyle}>
          These Terms govern your use of QuackTrack. By creating an account or using the service,
          you agree to these Terms and our Privacy Policy.
        </p>
      </header>

      <Section title="Eligibility And Accounts">
        <p style={paragraphStyle}>
          You must be at least 16 years old to use QuackTrack. You are responsible for providing accurate
          account information, keeping your password confidential, and all activity under your account.
          Contact us at <a href="mailto:support@quacktrack.tv" style={linkStyle}>support@quacktrack.tv</a>
          {' '}if you believe your account has been compromised.
        </p>
      </Section>

      <Section title="Your Content">
        <p style={paragraphStyle}>
          QuackTrack lets users create profiles, library entries, ratings, reviews, posts, comments,
          collections, follows, reactions, and other content. Some of this content is public by design,
          including public profiles, reviews, posts, comments, collections, and visible social activity.
          Public content may be visible to other users, search engines, social preview crawlers, and external
          sites that link to or cache public pages.
        </p>
        <p style={paragraphStyle}>
          You keep ownership of content you create. You grant QuackTrack a non-exclusive, worldwide,
          royalty-free license to host, store, copy, display, publish, modify for formatting or technical
          operation, and distribute your content as needed to operate, secure, improve, and promote the service.
          This license ends when your content is deleted, except where continued use is technically or legally
          necessary, such as backups, security records, or content that has already been shared with others.
        </p>
      </Section>

      <Section title="Acceptable Use">
        <BulletList items={[
          'Do not use QuackTrack if you are under 16.',
          'Do not post illegal, infringing, deceptive, abusive, hateful, harassing, threatening, exploitative, or sexually explicit content.',
          'Do not impersonate others or misrepresent your affiliation with a person, brand, or organization.',
          'Do not upload malware, attempt to bypass security, scrape at abusive volume, overload the service, or interfere with other users.',
          'Do not collect personal information from other users without permission.',
          'Do not use QuackTrack to violate law, third-party rights, TMDB terms, or these Terms.',
        ]} />
      </Section>

      <Section title="Reports And Moderation">
        <p style={paragraphStyle}>
          Report illegal content, rights violations, abuse, or Terms violations to
          {' '}<a href="mailto:support@quacktrack.tv" style={linkStyle}>support@quacktrack.tv</a>.
          Include the relevant URL, the reason for the report, and enough context for review.
        </p>
        <p style={paragraphStyle}>
          We may remove content, restrict visibility, suspend accounts, terminate accounts, or preserve records
          when needed to enforce these Terms, comply with law, protect users, or protect QuackTrack. This can
          include reports, warnings, suspensions, bans, delayed deletion for appeal or abuse-prevention purposes,
          and internal audit records for staff actions. Where appropriate, we may explain moderation decisions and
          allow you to request review by contacting the same email address.
        </p>
      </Section>

      <Section title="Account Deletion">
        <p style={paragraphStyle}>
          You may delete your account from Account settings. Account deletion is immediate and does not have a
          waiting period, grace period, or delayed removal window. Deletion removes your user account and user-owned
          database rows, including credentials, sessions, password reset and email verification tokens,
          library/progress, reviews, posts, comments, reactions, follows, notifications, collections, and
          recommendation cache. Managed avatar and banner objects are deleted before your account row is removed.
          Shared catalog metadata and TMDB cache records may remain because they are not user-specific after your
          links are removed. Non-user-owned security, moderation, audit, legal, provider log, and backup records may
          also remain where needed to operate the service, enforce these Terms, resolve disputes, prevent abuse, or
          comply with law.
        </p>
      </Section>

      <Section title="Catalog Data And TMDB">
        <p style={paragraphStyle}>
          QuackTrack uses TMDB and the TMDB APIs for movie and TV metadata and images, but is not endorsed,
          certified, or otherwise approved by TMDB. TMDB content and trademarks remain subject to TMDB's terms
          and policies. You may not use QuackTrack to misuse TMDB data or remove required attribution.
        </p>
      </Section>

      <Section title="Third-Party Services">
        <p style={paragraphStyle}>
          QuackTrack currently uses Supabase/Postgres for database storage, Cloudflare Workers for edge rendering
          and caching, Cloudflare R2 for managed profile media, Resend for transactional email, Bunny Fonts for
          font loading, TMDB for catalog metadata and images, and Discord as an optional community/support channel.
          These services may process technical data needed to provide their services.
        </p>
      </Section>

      <Section title="Service Changes And Availability">
        <p style={paragraphStyle}>
          QuackTrack may add, change, suspend, or remove features. We try to keep the service available, but we
          do not promise uninterrupted access, permanent storage of every item, or that every catalog item will
          always be complete or accurate.
        </p>
      </Section>

      <Section title="No Warranty">
        <p style={paragraphStyle}>
          QuackTrack is provided on an "as is" and "as available" basis. To the maximum extent allowed by law,
          we disclaim warranties of merchantability, fitness for a particular purpose, non-infringement,
          availability, accuracy, and reliability.
        </p>
      </Section>

      <Section title="Liability Limits">
        <p style={paragraphStyle}>
          To the maximum extent allowed by law, QuackTrack and its operators will not be liable for indirect,
          incidental, special, consequential, exemplary, or punitive damages, or for lost profits, lost data,
          business interruption, or loss of goodwill. Nothing in these Terms limits rights or liability that
          cannot be limited under mandatory law.
        </p>
      </Section>

      <Section title="Changes To These Terms">
        <p style={paragraphStyle}>
          We may update these Terms as QuackTrack changes. If a change materially affects your rights or
          obligations, we will provide reasonable notice in the product or by email when appropriate. Continued
          use after the updated Terms take effect means you accept the updated Terms.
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
