const DISCORD_INVITE_URL = 'https://discord.gg/gtMWWYYV';
const SUPPORT_EMAIL = 'support@quacktrack.tv';

import { Seo } from '../seo/Seo';

export function ContactPage() {
  return (
    <main className="container page-shell" style={pageStyle}>
      <Seo
        title="Contact Us | QuackTrack"
        description="Get in touch with the QuackTrack team. We would love to hear your feedback, feature requests, or questions."
        canonicalPath="/contact"
        type="website"
      />
      <section style={heroStyle}>
        <p style={eyebrowStyle}>Support</p>
        <h1 style={titleStyle}>Contact us</h1>
        <p style={leadStyle}>
          Need help with your QuackTrack account, data, or feedback? Reach us through email or Discord.
        </p>
      </section>

      <section style={gridStyle} aria-label="Contact channels">
        <ContactCard
          title="Email"
          body="Use email for account help, privacy questions, and anything that needs a direct reply."
          linkLabel={SUPPORT_EMAIL}
          href={`mailto:${SUPPORT_EMAIL}`}
        />
        <ContactCard
          title="Discord"
          body="Join the community server for updates, support, feedback, and discussion."
          linkLabel="QuackTrack"
          href={DISCORD_INVITE_URL}
          external
        />
      </section>
    </main>
  );
}

function ContactCard({
  title,
  body,
  linkLabel,
  href,
  external = false,
}: {
  title: string;
  body: string;
  linkLabel: string;
  href: string;
  external?: boolean;
}) {
  return (
    <article className="card" style={cardStyle}>
      <h2 style={cardTitleStyle}>{title}</h2>
      <p style={paragraphStyle}>{body}</p>
      <a
        href={href}
        target={external ? '_blank' : undefined}
        rel={external ? 'noopener noreferrer' : undefined}
        style={linkStyle}
      >
        {linkLabel}
      </a>
    </article>
  );
}

const pageStyle: React.CSSProperties = {
  maxWidth: 920,
};

const heroStyle: React.CSSProperties = {
  marginBottom: 32,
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
  maxWidth: 680,
  margin: '14px 0 0',
  color: 'var(--text-dim)',
  fontSize: 16,
  lineHeight: 1.65,
};

const gridStyle: React.CSSProperties = {
  display: 'grid',
  gridTemplateColumns: 'repeat(auto-fit, minmax(240px, 1fr))',
  gap: 14,
};

const cardStyle: React.CSSProperties = {
  padding: 18,
};

const cardTitleStyle: React.CSSProperties = {
  margin: 0,
  marginBottom: 8,
  fontSize: 18,
};

const paragraphStyle: React.CSSProperties = {
  margin: 0,
  color: 'var(--text-dim)',
  fontSize: 14,
  lineHeight: 1.65,
};

const linkStyle: React.CSSProperties = {
  display: 'inline-flex',
  marginTop: 16,
  color: 'var(--accent)',
  fontSize: 14,
  fontWeight: 700,
  textDecoration: 'none',
};
