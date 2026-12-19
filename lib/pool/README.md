# pool

Maps a slice over a fixed number of workers, each owning its own state, and writes results in input order.
A panic in a worker becomes an error through lib/safe.

It leaves out queues that grow, cancellation and retries.
