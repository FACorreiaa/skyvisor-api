alter table accounts drop constraint if exists accounts_email_format;
alter table accounts
    drop column if exists email_alerts,
    drop column if exists email;
