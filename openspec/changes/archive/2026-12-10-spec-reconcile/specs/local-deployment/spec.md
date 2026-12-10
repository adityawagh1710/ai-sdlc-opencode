## MODIFIED Requirements

### Requirement: Hardened runtime
The app container SHALL:
- run as a non-root user with a read-only root filesystem;
- have write access only to the data volume, the image-optimizer cache and an in-memory `/tmp`;
- run without a Go toolchain or build tools.

#### Scenario: Non-root process
- **WHEN** the running container is inspected
- **THEN** the server process runs as uid 10001, and writing outside `/app/data`, the cache directory and `/tmp` fails

#### Scenario: Temporary files do not persist
- **WHEN** the app writes a file under `/tmp` and the container is restarted
- **THEN** the file is gone, and nothing under `/tmp` reached the data volume
