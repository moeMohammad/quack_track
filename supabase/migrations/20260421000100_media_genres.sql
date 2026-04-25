-- Stashes the TMDB genre names directly on the media row so profile-level
-- genre breakdowns don't require a separate TMDB call per title. Populated
-- by MediaCatalogService when a title is first resolved.

alter table public.media
  add column if not exists genres text[] not null default array[]::text[];
