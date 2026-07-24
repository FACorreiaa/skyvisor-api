drop index if exists watches_team_active_idx;
alter table watches drop column if exists team_id;
drop index if exists team_members_account_unique;
drop table if exists team_members;
drop index if exists teams_owner_unique;
drop table if exists teams;
alter table accounts drop constraint if exists accounts_plan_check;
alter table accounts
    add constraint accounts_plan_check check (plan in ('free', 'pro'));
