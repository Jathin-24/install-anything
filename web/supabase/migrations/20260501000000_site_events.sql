-- Simple launch analytics for the website. One row per important action:
-- a page view, a command copy, or a workspace add. It stores no email,
-- no name and no free-text field. The service role is the only reader
-- and writer, so the public site never reads this table directly.

create table if not exists public.site_events (
  id          bigint generated always as identity primary key,
  event_type  text not null check (event_type in ('page_view', 'copy_command', 'add_tool')),
  path        text not null check (char_length(path) between 1 and 120 and path ~ '^/[A-Za-z0-9/._-]*$'),
  tool_name   text check (tool_name is null or tool_name ~ '^[a-z0-9][a-z0-9._-]{0,39}$'),
  created_at  timestamptz not null default now()
);

create index if not exists site_events_created_idx on public.site_events (created_at desc);
create index if not exists site_events_type_idx on public.site_events (event_type, created_at desc);

alter table public.site_events enable row level security;
revoke all on public.site_events from anon, authenticated;
grant all on public.site_events to service_role;
