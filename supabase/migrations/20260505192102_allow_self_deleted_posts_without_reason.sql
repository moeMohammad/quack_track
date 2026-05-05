alter table public.posts
  drop constraint if exists posts_deletion_reason_required;

alter table public.posts
  add constraint posts_deletion_reason_required
  check (
    deleted_at is null
    or (
      deleted_by = user_id
      and deletion_reason is null
    )
    or (
      deletion_reason is not null
      and char_length(btrim(deletion_reason)) between 1 and 1000
    )
  );
