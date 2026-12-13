-- Track when each cached public.media row was last verified against TMDB so
-- stale posters and display metadata can be refreshed periodically without
-- churning updated_at (and sitemap <lastmod>) when nothing changed.

alter table public.media
  add column if not exists metadata_synced_at timestamptz;

create index if not exists media_metadata_synced_at_idx
  on public.media (metadata_synced_at asc nulls first, updated_at asc);

drop trigger if exists media_set_updated_at on public.media;

create trigger media_set_updated_at
before update on public.media
for each row
when (
  old.media_type is distinct from new.media_type
  or old.tmdb_id is distinct from new.tmdb_id
  or old.title is distinct from new.title
  or old.original_title is distinct from new.original_title
  or old.overview is distinct from new.overview
  or old.release_year is distinct from new.release_year
  or old.release_date is distinct from new.release_date
  or old.poster_path is distinct from new.poster_path
  or old.backdrop_path is distinct from new.backdrop_path
  or old.rating_10 is distinct from new.rating_10
  or old.vote_count is distinct from new.vote_count
  or old.popularity is distinct from new.popularity
  or old.is_adult is distinct from new.is_adult
  or old.metadata is distinct from new.metadata
  or old.genres is distinct from new.genres
  or old.runtime_minutes is distinct from new.runtime_minutes
  or old.media_variant is distinct from new.media_variant
  or old.parent_media_id is distinct from new.parent_media_id
  or old.variant_season_number is distinct from new.variant_season_number
)
execute function private.set_updated_at();
