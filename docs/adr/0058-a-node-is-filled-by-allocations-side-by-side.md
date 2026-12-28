---
status: proposed
date: 2026-12-27
amends: 0042
---

# A node is filled by allocations side by side, and a card keeps the name Slurm gave it

An allocation has the size of the first run it was asked for. A later run that fitted in that size went to it, and waited there for the
runs that were in it, whatever was free on the node. Seen on cinaps's node22, 56 cpus and two cards, on 2026-12-27: runs of 4 cpus and a
card ran one after the other, half the node's cards idle. Those that did go side by side, in two allocations, were on the same card.

## Decision

- **A run goes where it can start now**: an allocation that is there and has room for it beside the runs in it; else another one, sized for
  it, if the node has room for both; else one that is there, where it waits its turn ( `internal/agent/allocchoice.go` ).
- **What a node has is what is declared of it** ( `hardware`, ADR 0057 ). Where nothing says it -- a partition, whose nodes Slurm chooses --
  nothing changes: a run waits its turn, and errand asks for no more of the cluster than before.
- **A card keeps its name.** Slurm tells a job given the second card `CUDA_VISIBLE_DEVICES=1`. errand's queue counts the cards of the
  allocation from zero, and wrote that rank in the variable: `0`, the first card, another job's. The queue still counts by rank
  ( `ERRAND_CLAIM` ); the variable has the name ( `queue.CardsSaid` ).
- **One process is on one node**: `--nodes 1` is said, without which `--nodelist node22 --gpus 2` was given node20 as well.
- **A push of 20 MB or more is said before it is made**: said after only, it looked like a command that hangs.

## Consequences

- A small run after a large one uses the allocation of the large one while it is kept, and not one of its own.
- Several allocations may be kept at once on a node, each for its `keep_alive` ( a minute ) after its last run.
- Other users' jobs are not looked at: an allocation asked where the declared room is taken by somebody waits in Slurm's queue, though the
  run might have had its turn sooner in one that is there.
