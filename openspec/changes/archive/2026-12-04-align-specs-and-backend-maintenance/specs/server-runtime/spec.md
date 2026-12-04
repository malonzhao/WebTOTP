# Spec Delta

## MODIFIED Requirements

### Requirement: Graceful shutdown
The system SHALL, on `SIGTERM` or `SIGINT`, stop accepting new connections, let in-flight requests finish within 8 seconds, close the database, and exit with status 0. When in-flight requests are still running after 8 seconds, the system SHALL close their connections, close the database, log an error, and exit with status 1.

#### Scenario: Container stop
- **WHEN** the container receives `SIGTERM` while idle
- **THEN** the process exits with status 0 within the container's stop timeout, and the database file opens cleanly afterwards

#### Scenario: Request outlasting the shutdown timeout
- **WHEN** the process receives `SIGTERM` while a request is still being processed after 8 seconds
- **THEN** the process logs an error, exits with status 1, and the database file opens cleanly afterwards
