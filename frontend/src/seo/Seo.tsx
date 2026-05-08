import { Helmet } from 'react-helmet-async';
import { INDEX_ROBOTS } from './robots';
import { DEFAULT_SEO_DESCRIPTION, absoluteSeoUrl, plainTextSummary } from './utils';

interface SeoProps {
  title: string;
  description?: string | null;
  canonicalPath?: string | null;
  imageUrl?: string | null;
  robots?: string | null;
  type?: 'website' | 'article';
}

export function Seo({
  title,
  description = DEFAULT_SEO_DESCRIPTION,
  canonicalPath,
  imageUrl,
  robots = INDEX_ROBOTS,
  type = 'article',
}: SeoProps) {
  const resolvedDescription = plainTextSummary(description, DEFAULT_SEO_DESCRIPTION);
  const canonicalUrl = canonicalPath ? absoluteSeoUrl(canonicalPath) : null;
  const resolvedImageUrl = imageUrl ? absoluteSeoUrl(imageUrl) : null;

  return (
    <Helmet>
      <title>{title}</title>
      <meta name="description" content={resolvedDescription} />
      <meta name="robots" content={robots || INDEX_ROBOTS} />
      {canonicalUrl && <link rel="canonical" href={canonicalUrl} />}
      <meta property="og:site_name" content="QuackTrack" />
      <meta property="og:type" content={type} />
      <meta property="og:title" content={title} />
      <meta property="og:description" content={resolvedDescription} />
      {canonicalUrl && <meta property="og:url" content={canonicalUrl} />}
      {resolvedImageUrl && <meta property="og:image" content={resolvedImageUrl} />}
      <meta name="twitter:card" content={resolvedImageUrl ? 'summary_large_image' : 'summary'} />
      <meta name="twitter:title" content={title} />
      <meta name="twitter:description" content={resolvedDescription} />
      {resolvedImageUrl && <meta name="twitter:image" content={resolvedImageUrl} />}
    </Helmet>
  );
}
