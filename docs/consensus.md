# Consensus: teaching-grade Snowball

Five validators, honest majority, no staking, no slashing and no validator-set changes. The goal is to show the moving parts of a sampling-based protocol in a few hundred lines of Go (`node/consensus/`), not to be safe against an adversary.

## One height, step by step

```mermaid
sequenceDiagram
  participant P as proposer (round-robin)
  participant N as every node
  participant S as K sampled peers
  P->>N: gossip block h on topic "blocks"
  N->>N: re-execute in the EVM, check the state root, keep as candidate
  loop every 50 ms until decided
    N->>S: /snowball/1 "which id do you prefer at h?"
    S-->>N: preferred or finalised id, plus their head height
    N->>N: Snowball update (alpha votes? same id as last time?)
  end
  N->>N: beta consecutive successes: finalise, commit state, write Pebble
```

1. **Proposal.** Height `h`, round `r` is proposed by validator `((h + r) mod N) + 1`. The proposer waits `BLOCK_INTERVAL` (1 s) after its own last finalisation, takes executable txs from its mempool (nonce order per sender), executes them, seals the header (state root, gas used, its id and a millisecond timestamp in `extraData`) and gossips the RLP block.
2. **Candidates.** Every node re-executes a received block on its own copy of the parent state. Only a block whose re-computed hash matches (so the state root matches) becomes a candidate. The first candidate is the initial preference.
3. **Sampling.** Each node repeatedly asks `K` random connected peers for their preference at `h`. A peer answers with its finalised id if it already decided `h`, its current preference otherwise, or nothing.
4. **Snowball update** (`snowball.go`): if one id gets at least `alpha` of the `K` answers, its confidence grows by one and it becomes the preference when its confidence passes the current preference's; the consecutive counter grows if it is the same id as the last successful query, otherwise it restarts at 1. A query without `alpha` matching answers resets the counter.
5. **Decision.** After `beta` consecutive successful queries for the preferred id the node finalises it: commits the state to the in-memory trie database, writes block, receipts and state root to Pebble, prunes the mempool and moves on to `h + 1`.

## Parameters

| Env var | Default | Meaning |
|---|---|---|
| `SNOWBALL_K` | 3 | Peers sampled per query. With 4 peers, a node with one peer down still samples 3 live ones most of the time. |
| `SNOWBALL_ALPHA` | 2 | Answers for the same id needed for a successful query: a majority of `K`. |
| `SNOWBALL_BETA` | 5 | Consecutive successful queries needed to decide. Higher means slower but more certain finality. |
| `BLOCK_INTERVAL` | 1s | Pause between finalising `h - 1` and proposing `h`. |
| `PROPOSER_TIMEOUT` | 3s | After `BLOCK_INTERVAL + PROPOSER_TIMEOUT` with no candidate, the round goes up by one and the next validator proposes. |

With these values a block is decided after about five 50 ms polls once it has spread: measured finality is about 250 ms locally (`proof/phase1-local/tests/integration-finality.txt`).

## Liveness with a node down

When validator 4 is down, its heights get no proposal. After 4 s every node moves to round 1 and validator 5 proposes instead (`proposer_timeouts_total`, and `"round":1` in node 5's log). Sampling still reaches `alpha = 2` among the 3 sampled live peers, so finality continues.

## Catch-up

A restarted node first **replays** the blocks in its own Pebble store through the EVM to rebuild the in-memory state (and checks each root). When a query answer or a gossiped block shows a peer ahead of it, it pulls finalised blocks over `/sync/1` (256 per request), re-executes each one and checks its root before committing. In the crash drill node 4 replays 132 local blocks and then fetches 25 more in about 0.2 s.

## Gossip

Blocks and transactions travel on gossipsub topics `blocks` and `txs`. Because the validator set is fixed, every static peer is a gossipsub **direct peer**: messages are always pushed to it, without mesh grafting or the prune backoff that would otherwise follow a restart. A proposal that arrives one or two heights early (for example while a restarted node is still syncing) is buffered and becomes a candidate as soon as its parent is finalised. Without that buffer the crash drill showed a restarted node staying exactly one block behind and only ever syncing.

## What this does not do

- Byzantine nodes: an equivocating proposer or a lying responder is not handled beyond "the root must match on re-execution".
- Avalanche's DAG, chits, transitive voting and the Snowman chain rules.
- Validator keys: libp2p identities and coinbase addresses are derived from the validator index (`p2p.Key`) so peers can be configured by index. Fine for a lab, never for a real network.
