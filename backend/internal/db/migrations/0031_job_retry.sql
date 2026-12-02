-- Job retries (openspec change add-sharing-groups-dashboards): a job that
-- asked to be retried is pending again, but may only be claimed once
-- run_after has passed. NULL means at once.

ALTER TABLE jobs ADD COLUMN run_after TEXT;
