-- Contact profile for alert delivery. Email is mirrored from the OIDC principal
-- on sign-in; travelers can disable alerts without leaving the free plan.
alter table accounts
    add column email text,
    add column email_alerts boolean not null default true;

alter table accounts
    add constraint accounts_email_format check (
        email is null or email ~* '^[^@\s]+@[^@\s]+\.[^@\s]+$'
    );
