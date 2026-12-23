-- name: Accept :execrows
INSERT INTO notifier.inbox (event_id, order_id, user_id, status, sequence)
VALUES (sqlc.arg(event_id)::text::uuid, sqlc.arg(order_id)::text::uuid,
       sqlc.arg(user_id)::text::uuid, sqlc.arg(status)::text, sqlc.arg(sequence)::bigint)
ON CONFLICT DO NOTHING;

-- name: GetEvent :one
SELECT order_id::text AS order_id, user_id::text AS user_id, status, sequence FROM notifier.inbox
WHERE event_id = sqlc.arg(event_id)::text::uuid;

-- name: SetLegacySequence :execrows
UPDATE notifier.inbox SET sequence = sqlc.arg(sequence)::bigint
WHERE event_id = sqlc.arg(event_id)::text::uuid
  AND (sequence IS NULL OR sequence = sqlc.arg(sequence)::bigint);

-- name: Claim :one
UPDATE notifier.inbox AS job
SET lease_until = clock_timestamp() + make_interval(secs => sqlc.arg(ttl_seconds)::double precision),
    attempts = job.attempts + 1
FROM (
    SELECT pending.event_id FROM notifier.inbox AS pending
    WHERE pending.processed_at IS NULL AND pending.available_at <= clock_timestamp()
      AND (pending.lease_until IS NULL OR pending.lease_until <= clock_timestamp())
      AND (
          pending.sequence IS NULL OR pending.sequence = 1 OR EXISTS (
              SELECT 1 FROM notifier.inbox AS previous
              WHERE previous.order_id = pending.order_id
                AND previous.sequence = pending.sequence - 1
                AND previous.processed_at IS NOT NULL
          )
      )
    ORDER BY pending.available_at, pending.event_id
    FOR UPDATE OF pending SKIP LOCKED LIMIT 1
) AS candidate
WHERE job.event_id = candidate.event_id
RETURNING job.event_id::text AS event_id, job.order_id::text AS order_id, job.user_id::text AS user_id, job.status, job.sequence, job.attempts;

-- name: MarkProcessed :exec
UPDATE notifier.inbox SET processed_at = clock_timestamp(), lease_until = NULL
WHERE event_id = sqlc.arg(event_id)::text::uuid AND attempts = sqlc.arg(attempts)
  AND processed_at IS NULL AND lease_until > clock_timestamp();

-- name: Retry :exec
UPDATE notifier.inbox SET available_at = clock_timestamp() + make_interval(secs => sqlc.arg(retry_seconds)::double precision), lease_until = NULL
WHERE event_id = sqlc.arg(event_id)::text::uuid AND attempts = sqlc.arg(attempts)
  AND processed_at IS NULL AND lease_until > clock_timestamp();
