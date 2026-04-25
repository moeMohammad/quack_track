with comment_previews as (
  select
    id,
    case
      when char_length(compact_body) <= 160 then compact_body
      else rtrim(left(compact_body, 157)) || '...'
    end as preview
  from (
    select
      id,
      btrim(regexp_replace(body, '\s+', ' ', 'g')) as compact_body
    from public.comments
  ) compact_comments
)
update public.notifications n
set preview = cp.preview
from comment_previews cp
where n.comment_id = cp.id
  and n.notification_type in ('post_commented', 'comment_replied')
  and n.preview is distinct from cp.preview;
