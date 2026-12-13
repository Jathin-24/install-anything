-- Double opt-in and one-click unsubscribe for the launch waitlist.
-- A visitor confirms the address before any launch mail can reach it.
-- The raw address is only used inside the database; tokens are random.

alter table public.waitlist_submissions
  add column if not exists confirm_token text,
  add column if not exists confirmed_at timestamptz,
  add column if not exists unsubscribe_token text,
  add column if not exists unsubscribed_at timestamptz;

create unique index if not exists waitlist_confirm_token_idx
  on public.waitlist_submissions (confirm_token)
  where confirm_token is not null;

create unique index if not exists waitlist_unsubscribe_token_idx
  on public.waitlist_submissions (unsubscribe_token)
  where unsubscribe_token is not null;

create index if not exists waitlist_confirmed_idx
  on public.waitlist_submissions (confirmed_at, created_at);

-- Only confirmed, subscribed rows can be claimed for a launch message.
-- The old signature is replaced so a stale caller cannot bypass the check.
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
      and confirmed_at is not null
      and unsubscribed_at is null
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

revoke all on function public.claim_waitlist_announcement(integer, uuid[]) from public, anon, authenticated;
grant execute on function public.claim_waitlist_announcement(integer, uuid[]) to service_role;
