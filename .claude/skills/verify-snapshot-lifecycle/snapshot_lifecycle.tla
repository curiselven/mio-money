---------------------------- MODULE snapshot_lifecycle ----------------------------
\* Formal model of the snapshot confirm / reject / undo ordering in
\* internal/domain/service.go and internal/store/snapshots.go.
\*
\* Each service call is split at the statement boundary the code actually has:
\* a read (GetSnapshot / LastConfirmed) and a later write (UpdateSnapshotStatus).
\* snapshots.go:71 writes unconditionally, so a write applies even when the
\* status changed after the read. AtomicCAS = TRUE models the fix: the guard and
\* the write are one atomic step. For confirm/reject the guard is status =
\* "pending"; for undo it is "the target is still the account's current
\* confirmed snapshot", which a status-only guard does not express.
\*
\* Not modeled: anomaly refusal, writableAccount/archival checks, Submit, purpose
\* changes, loan schedules, SQLite locking, crash recovery, more than two
\* snapshots or actors. Anomaly and archival checks only remove executions, so
\* they cannot hide a violation. Two actors and two snapshots are enough to
\* expose the check-then-act races below.

EXTENDS Naturals, FiniteSets, Sequences, TLC

CONSTANTS S1, S2, Clients, AtomicCAS

Snapshots == {S1, S2}
Statuses == {"pending", "confirmed", "rejected", "undone"}
Outcomes == {"confirmed", "rejected"}

VARIABLES
    status,          \* status[s] \in Statuses
    confirmedSeq,    \* snapshot ids in the order they became confirmed
    local,           \* local[c] = [pc |-> ..., op |-> ..., target |-> ..., seen |-> ...]
    pendingExits,    \* pendingExits[s] = successful writes that left pending
    undoWrites,      \* successful undo writes
    undoNonCurrent   \* successful undo writes whose target was not current

vars == <<status, confirmedSeq, local, pendingExits, undoWrites, undoNonCurrent>>

Elems(seq) == {seq[i] : i \in 1..Len(seq)}

ConfirmedInSeq == SelectSeq(confirmedSeq, LAMBDA s: status[s] = "confirmed")

currentConfirmed ==
    LET c == ConfirmedInSeq
    IN IF Len(c) = 0 THEN "none" ELSE c[Len(c)]

ClientSymmetry == Permutations(Clients)

Init ==
    /\ status = [s \in Snapshots |-> IF s = S1 THEN "confirmed" ELSE "pending"]
    /\ confirmedSeq = <<S1>>
    /\ local = [c \in Clients |->
            [pc |-> "idle", op |-> "none", target |-> "none", seen |-> "none"]]
    /\ pendingExits = [s \in Snapshots |-> 0]
    /\ undoWrites = 0
    /\ undoNonCurrent = 0

\* service.go:188-194 (confirm) and :226-232 (reject): read the row, then test
\* Status != pending. The test uses the value read here, not a fresh read.
ResolveRead(c, s, o) ==
    /\ local[c].pc = "idle"
    /\ o \in Outcomes
    /\ local' = [local EXCEPT ![c] =
            [pc |-> "write", op |-> o, target |-> s, seen |-> status[s]]]
    /\ UNCHANGED <<status, confirmedSeq, pendingExits, undoWrites, undoNonCurrent>>

\* service.go:208 (confirm) and :233 (reject) call UpdateSnapshotStatus, which at
\* snapshots.go:71 is an unconditional UPDATE ... WHERE id = ?. With AtomicCAS it
\* is modeled as UPDATE ... WHERE id = ? AND status = 'pending'.
ResolveWrite(c) ==
    LET s == local[c].target
        applies == local[c].seen = "pending" /\ (~AtomicCAS \/ status[s] = "pending")
    IN \/ /\ local[c].pc = "write"
          /\ local[c].op \in Outcomes
          /\ applies
          /\ status' = [status EXCEPT ![s] = local[c].op]
          /\ pendingExits' = [pendingExits EXCEPT ![s] = @ + 1]
          /\ confirmedSeq' = IF local[c].op = "confirmed"
                             THEN Append(confirmedSeq, s)
                             ELSE confirmedSeq
          /\ local' = [local EXCEPT ![c].pc = "done"]
          /\ UNCHANGED <<undoWrites, undoNonCurrent>>
       \/ /\ local[c].pc = "write"
          /\ local[c].op \in Outcomes
          /\ ~applies
          /\ local' = [local EXCEPT ![c].pc = "done"]
          /\ UNCHANGED <<status, confirmedSeq, pendingExits, undoWrites, undoNonCurrent>>

\* service.go:245 (Undo) and :275-281 (UndoSnapshot): LastConfirmed reads the
\* latest confirmed row; the snapshot id is chosen here.
UndoRead(c) ==
    /\ local[c].pc = "idle"
    /\ currentConfirmed # "none"
    /\ local' = [local EXCEPT ![c] =
            [pc |-> "write", op |-> "undo", target |-> currentConfirmed,
             seen |-> status[currentConfirmed]]]
    /\ UNCHANGED <<status, confirmedSeq, pendingExits, undoWrites, undoNonCurrent>>

\* service.go:252 and :282 call UpdateSnapshotStatus with StatusUndone, again an
\* unconditional UPDATE. With AtomicCAS the write applies only while the target
\* is still the account's current confirmed snapshot.
UndoWrite(c) ==
    LET s == local[c].target
        applies == ~AtomicCAS \/ s = currentConfirmed
    IN \/ /\ local[c].pc = "write"
          /\ local[c].op = "undo"
          /\ applies
          /\ status' = [status EXCEPT ![s] = "undone"]
          /\ undoWrites' = undoWrites + 1
          /\ undoNonCurrent' = IF s = currentConfirmed
                               THEN undoNonCurrent
                               ELSE undoNonCurrent + 1
          /\ local' = [local EXCEPT ![c].pc = "done"]
          /\ UNCHANGED <<confirmedSeq, pendingExits>>
       \/ /\ local[c].pc = "write"
          /\ local[c].op = "undo"
          /\ ~applies
          /\ local' = [local EXCEPT ![c].pc = "done"]
          /\ UNCHANGED <<status, confirmedSeq, pendingExits, undoWrites, undoNonCurrent>>

\* A client process can make another call after a call returns, so it returns to
\* idle instead of terminating the model.
Restart(c) ==
    /\ local[c].pc = "done"
    /\ local' = [local EXCEPT ![c] =
            [pc |-> "idle", op |-> "none", target |-> "none", seen |-> "none"]]
    /\ UNCHANGED <<status, confirmedSeq, pendingExits, undoWrites, undoNonCurrent>>

Next ==
    \E c \in Clients:
        \/ UndoRead(c)
        \/ UndoWrite(c)
        \/ Restart(c)
        \/ \E s \in Snapshots: ResolveRead(c, s, "confirmed")
        \/ \E s \in Snapshots: ResolveRead(c, s, "rejected")
        \/ ResolveWrite(c)

Spec == Init /\ [][Next]_vars

\* A pending snapshot leaves pending at most once, so it is never both rejected
\* and confirmed, and confirm/reject is never applied twice.
NoDoubleTransition == \A s \in Snapshots: pendingExits[s] <= 1

\* A snapshot is confirmed at most once.
NoDuplicateConfirm == Len(confirmedSeq) = Cardinality(Elems(confirmedSeq))

\* Every applied undo removes the account's current confirmed snapshot.
UndoOnlyCurrent == undoNonCurrent = 0

TypeOK ==
    /\ \A s \in Snapshots: status[s] \in Statuses
    /\ \A s \in Snapshots: pendingExits[s] \in Nat
    /\ undoWrites \in Nat
    /\ undoNonCurrent \in Nat
    /\ \A c \in Clients: local[c].pc \in {"idle", "write", "done"}
    /\ \A c \in Clients: local[c].op \in {"none"} \cup Outcomes \cup {"undo"}
    /\ \A c \in Clients: local[c].target \in Snapshots \cup {"none"}
    /\ \A c \in Clients: local[c].seen \in Statuses \cup {"none"}
====================================================================================
