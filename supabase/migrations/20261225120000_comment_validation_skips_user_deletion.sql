-- Deleting a user sets comments.reply_to_user_id to null on replies other people
-- wrote to them. That update fired the reply validation while the parent comment
-- was being deleted too, so it raised 'Parent comment does not exist.' and
-- aborted account deletion and the expired-ban purge. Only validate when a
-- column the check depends on is written.
drop trigger if exists comments_validate_reply_depth on public.comments;
create trigger comments_validate_reply_depth
before insert or update of parent_comment_id, target_type, post_id, review_id, activity_event_id
on public.comments
for each row execute function private.validate_comment_reply_depth();
