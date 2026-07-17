drop index if exists watches_account_created_idx;
drop index if exists watches_active_idx;
drop index if exists watches_account_flight_active;
drop table if exists watches;

alter table accounts drop constraint if exists accounts_plan_check;
alter table accounts
    drop column if exists stripe_subscription_id,
    drop column if exists stripe_customer_id,
    drop column if exists pro_trial_used,
    drop column if exists watch_limit,
    drop column if exists plan;
