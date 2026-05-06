create index if not exists announcements_created_by_idx
  on public.announcements (created_by)
  where created_by is not null;

create index if not exists announcements_updated_by_idx
  on public.announcements (updated_by)
  where updated_by is not null;
