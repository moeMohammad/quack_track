-- Sessions are only ever marked revoked or left to expire, and reset and
-- verification tokens are never removed, so these tables grow without bound.
-- Rows stay for a while after they stop working so recent abuse can still be
-- traced, then this removes them. Credentials and users are never touched.
create or replace function private.purge_expired_auth_rows()
returns void
language plpgsql
security definer
set search_path = ''
as $$
begin
  delete from private.user_sessions
  where expires_at < now() - interval '30 days'
    or revoked_at < now() - interval '30 days';

  delete from private.password_reset_tokens
  where expires_at < now() - interval '7 days';

  delete from private.email_verification_tokens
  where expires_at < now() - interval '7 days';
end;
$$;

-- Only the cron job, which runs as the owner, needs this.
revoke all on function private.purge_expired_auth_rows() from public;

do $$
begin
  if exists (select 1 from pg_available_extensions where name = 'pg_cron') then
    create extension if not exists pg_cron;
    perform cron.schedule(
      'purge-expired-auth-rows',
      '15 4 * * *',
      'select private.purge_expired_auth_rows()'
    );
  else
    raise notice 'pg_cron unavailable; skipping auth row cleanup schedule';
  end if;
exception
  when insufficient_privilege then
    raise notice 'pg_cron scheduling skipped: %', sqlerrm;
end $$;
