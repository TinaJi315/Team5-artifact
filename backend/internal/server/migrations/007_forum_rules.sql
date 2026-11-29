-- When the account agreed to the support forum rules. Posting and replying need it.
ALTER TABLE users ADD COLUMN forum_rules_accepted_at timestamptz;
