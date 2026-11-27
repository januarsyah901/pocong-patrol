DROP INDEX idx_jobs_wamid;
DROP INDEX idx_conversations_expiring;
DROP INDEX idx_jobs_pending;
DROP INDEX idx_status_events_issue_created;
DROP INDEX idx_reports_reporter_created;
DROP INDEX idx_reports_issue_reporter;
DROP INDEX idx_reports_wamid;
DROP INDEX idx_issues_ticket_code;
DROP INDEX idx_issues_severity_created;
DROP INDEX idx_issues_cat_status;
DROP INDEX idx_reports_geom_gist;
DROP INDEX idx_issues_centroid_gist;

DROP TABLE geocode_cache;
DROP TABLE jobs;
DROP TABLE admins;
DROP TABLE status_events;
DROP TABLE reports;
DROP TABLE issues;
DROP TABLE conversations;
DROP TABLE reporters;

DROP EXTENSION postgis;
