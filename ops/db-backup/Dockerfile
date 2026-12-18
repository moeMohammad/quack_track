# The Postgres client major version must match the server (currently 17).
# pg_dump refuses to dump a newer server, so bump this when the database is upgraded.
FROM alpine:3.24

RUN apk add --no-cache postgresql17-client curl jq ca-certificates \
  && pg_dump --version \
  && adduser -D -u 10001 backup

COPY --chmod=0755 backup.sh restore.sh /app/

USER backup
WORKDIR /tmp

ENTRYPOINT ["/app/backup.sh"]
