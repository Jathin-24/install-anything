-- Admin-editable tool pages. One row per tool: an image URL, a longer
-- description, a custom install command and a hidden flag. The built-in
-- preset JSON stays the source of truth for package IDs; these rows only
-- override what the website shows. image_url is an https link or a small
-- uploaded image stored as a data: URL. Service role only.

create table if not exists public.tool_overrides (
  name          text primary key check (name ~ '^[a-z0-9][a-z0-9._-]{0,39}$'),
  image_url     text check (image_url is null or char_length(image_url) <= 1400000),
  description   text check (description is null or char_length(description) <= 500),
  command       text check (command is null or char_length(command) <= 300),
  hidden        boolean not null default false,
  updated_at    timestamptz not null default now(),
  updated_by    text check (updated_by is null or char_length(updated_by) <= 254)
);

alter table public.tool_overrides enable row level security;

revoke all on public.tool_overrides from anon, authenticated;
grant all on public.tool_overrides to service_role;
