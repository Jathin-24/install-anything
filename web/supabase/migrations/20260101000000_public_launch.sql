create table if not exists public.waitlist_submissions (
  id uuid primary key default gen_random_uuid(),
  email text not null unique check (char_length(email) between 3 and 254),
  name text check (name is null or char_length(name) <= 80),
  role text check (role is null or char_length(role) <= 60),
  consent_version text not null,
  consented_at timestamptz not null default now(),
  created_at timestamptz not null default now()
);

create table if not exists public.repository_requests (
  id uuid primary key default gen_random_uuid(),
  repository_url text not null check (repository_url ~ '^https://github\.com/[^/]+/[^/]+$'),
  project_name text not null check (char_length(project_name) between 1 and 100),
  description text not null check (char_length(description) between 1 and 1200),
  contact_email text check (contact_email is null or char_length(contact_email) <= 254),
  contact_consent boolean not null default false,
  status text not null default 'submitted' check (status in ('submitted', 'reviewing', 'accepted', 'declined')),
  created_at timestamptz not null default now(),
  check (contact_email is null or contact_consent)
);

create table if not exists public.install_events (
  id bigint generated always as identity primary key,
  event_id text not null unique check (event_id ~ '^[a-f0-9]{32}$'),
  cli_version text not null check (char_length(cli_version) between 1 and 40),
  os text not null check (char_length(os) between 1 and 20),
  arch text not null check (char_length(arch) between 1 and 20),
  created_at timestamptz not null default now()
);

create index if not exists install_events_created_at_idx on public.install_events (created_at);

create table if not exists public.api_rate_limits (
  subject_hash text primary key check (char_length(subject_hash) <= 100),
  request_count integer not null check (request_count > 0),
  reset_at timestamptz not null,
  updated_at timestamptz not null default now()
);

create index if not exists api_rate_limits_reset_at_idx on public.api_rate_limits (reset_at);

alter table public.waitlist_submissions enable row level security;
alter table public.repository_requests enable row level security;
alter table public.install_events enable row level security;
alter table public.api_rate_limits enable row level security;

revoke all on public.waitlist_submissions, public.repository_requests, public.install_events, public.api_rate_limits from anon, authenticated;
grant all on public.waitlist_submissions, public.repository_requests, public.install_events, public.api_rate_limits to service_role;
grant usage, select on sequence public.install_events_id_seq to service_role;
grant usage, select on sequence public.waitlist_submissions_id_seq, public.repository_requests_id_seq to service_role;

create or replace function public.consume_public_rate_limit(
  p_subject_hash text,
  p_maximum integer,
  p_window_seconds integer
) returns boolean
language plpgsql
security definer
set search_path = pg_catalog, public, pg_temp
as $$
declare
  current_count integer;
begin
  if p_subject_hash is null or char_length(p_subject_hash) > 100
     or p_maximum is null or p_maximum < 1
     or p_window_seconds is null or p_window_seconds < 1 or p_window_seconds > 86400 then
    raise exception 'invalid rate limit arguments';
  end if;

  delete from public.api_rate_limits where reset_at < now() - interval '1 hour';
  delete from public.install_events where created_at < now() - interval '13 months';

  insert into public.api_rate_limits (subject_hash, request_count, reset_at, updated_at)
  values (p_subject_hash, 1, now() + make_interval(secs => p_window_seconds), now())
  on conflict (subject_hash) do update
  set request_count = case
        when public.api_rate_limits.reset_at <= now() then 1
        else public.api_rate_limits.request_count + 1
      end,
      reset_at = case
        when public.api_rate_limits.reset_at <= now() then now() + make_interval(secs => p_window_seconds)
        else public.api_rate_limits.reset_at
      end,
      updated_at = now()
  returning request_count into current_count;

  return current_count <= p_maximum;
end;
$$;

revoke all on function public.consume_public_rate_limit(text, integer, integer) from public, anon, authenticated;
grant execute on function public.consume_public_rate_limit(text, integer, integer) to service_role;
