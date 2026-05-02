create table public.collections (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references public.users (id) on delete cascade,
  name text not null,
  slug text not null,
  description text,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  constraint collections_name_length check (char_length(btrim(name)) between 1 and 80),
  constraint collections_description_length check (description is null or char_length(description) <= 500),
  constraint collections_slug_format check (slug = lower(slug) and slug ~ '^[a-z0-9]+(?:-[a-z0-9]+)*$'),
  constraint collections_unique_user_slug unique (user_id, slug)
);

create table public.collection_items (
  id uuid primary key default gen_random_uuid(),
  collection_id uuid not null references public.collections (id) on delete cascade,
  media_id uuid not null references public.media (id) on delete cascade,
  position integer not null,
  added_at timestamptz not null default now(),
  constraint collection_items_position_nonnegative check (position >= 0),
  constraint collection_items_unique_collection_media unique (collection_id, media_id)
);

create index collections_user_created_idx
  on public.collections (user_id, created_at desc);

create index collection_items_collection_position_idx
  on public.collection_items (collection_id, position, added_at);

create trigger collections_set_updated_at
before update on public.collections
for each row execute function private.set_updated_at();

alter table public.collections enable row level security;
alter table public.collection_items enable row level security;
