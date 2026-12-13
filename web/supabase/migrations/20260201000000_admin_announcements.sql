-- Invite-only admin console for the launch waitlist.
-- Adds per-recipient announcement tracking and atomic claim/lease RPCs.
-- Public signup stays disabled: admin accounts are created manually in Supabase Auth,
-- and the server enforces an ADMIN_EMAILS allowlist.

alter table public.waitlist_submissions
  add column if not exists announcement_status text not null default 'pending'
    check (announcement_status in ('pending', 'sending', 'sent', 'failed')),
  add column if not exists announcement_claimed_at timestamptz,
  add column if not exists announcement_sent_at timestamptz,
  add column if not exists announcement_attempts integer not null default 0
    check (announcement_attempts >= 0),
  add column if not exists announcement_error text
    check (announcement_error is null or char_length(announcement_error) <= 300);

create index if not exists waitlist_announcement_status_idx
  on public.waitlist_submissions (announcement_status, created_at);

-- Claim a batch of consented recipients for one announcement attempt.
-- Rows already sent are never selected. A stale 'sending' lease is retried
-- after ten minutes so a crashed run cannot block the campaign forever.
create or replace function public.claim_waitlist_announcement(
  p_limit integer,
  p_exclude uuid[] default '{}'
) returns setof public.waitlist_submissions
language plpgsql
security definer
set search_path = pg_catalog, public, pg_temp
as $$
begin
  if p_limit is null or p_limit < 1 or p_limit > 50 then
    raise exception 'invalid claim limit';
  end if;
  if p_exclude is null then
    p_exclude := '{}';
  end if;

  return query
  with candidates as (
    select id
    from public.waitlist_submissions
    where consented_at is not null
      and not (id = any (p_exclude))
      and (
        announcement_status in ('pending', 'failed')
        or (announcement_status = 'sending' and announcement_claimed_at < now() - interval '10 minutes')
      )
    order by created_at
    for update skip locked
    limit p_limit
  )
  update public.waitlist_submissions as w
  set announcement_status = 'sending',
      announcement_claimed_at = now(),
      announcement_attempts = w.announcement_attempts + 1,
      announcement_error = null
  from candidates as c
  where w.id = c.id
  returning w.*;
end;
$$;

create or replace function public.finish_waitlist_announcement(
  p_id uuid,
  p_success boolean,
  p_error text default null
) returns void
language plpgsql
security definer
set search_path = pg_catalog, public, pg_temp
as $$
begin
  if p_id is null or p_success is null then
    raise exception 'invalid announcement update';
  end if;

  update public.waitlist_submissions
  set announcement_status = case when p_success then 'sent' else 'failed' end,
      announcement_sent_at = case when p_success then now() else announcement_sent_at end,
      announcement_claimed_at = null,
      announcement_error = case
        when p_success then null
        else left(coalesce(p_error, 'unknown error'), 300)
      end
  where id = p_id and announcement_status = 'sending';
end;
$$;

revoke all on function public.claim_waitlist_announcement(integer, uuid[]) from public, anon, authenticated;
revoke all on function public.finish_waitlist_announcement(uuid, boolean, text) from public, anon, authenticated;
grant execute on function public.claim_waitlist_announcement(integer, uuid[]) to service_role;
grant execute on function public.finish_waitlist_announcement(uuid, boolean, text) to service_role;
