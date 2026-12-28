import Lean.Data.Json
-- Draft decision model. The two holdings in each direction are projected
-- from authoritative state for this command, never supplied by a player.
-- specscore:formalizes feature/trading#req:ports
-- specscore:formalizes feature/trading#req:bank
-- specscore:formalizes feature/trading#req:players
-- specscore:formalizes feature/trading#req:settle
namespace Trading
open Lean

structure Home where
  vertex : Nat
  owner : Nat
  level : Nat
  deriving ToJson

structure Port where
  west : Nat
  east : Nat
  kind : Nat -- zero means generic
  deriving ToJson

structure Deal where
  revision : Nat
  actor : Nat
  peer : Nat -- zero means bank
  give : Nat
  pay : Nat
  take : Nat
  receive : Nat
  deriving DecidableEq, ToJson

structure Stock where
  myGive : Nat
  myTake : Nat
  theirGive : Nat
  theirTake : Nat
  deriving DecidableEq, ToJson

structure View where
  revision : Nat
  active : Nat
  trading : Bool
  living : List Nat
  enabled : List Nat
  ports : List Port
  homes : List Home
  used : List Nat
  assent : Option Deal
  stock : Stock
  deriving ToJson

def controls (homes : List Home) (owner : Nat) (port : Port) : Bool :=
  homes.any fun h => h.owner == owner && 1 <= h.level && h.level <= 3 &&
    (h.vertex == port.west || h.vertex == port.east)

def access (s : View) (kind : Nat) : Bool :=
  s.ports.any fun p => p.kind == kind && controls s.homes s.active p

def rate (s : View) (payment : Nat) : Nat :=
  if payment != 0 && access s payment then 2 else if access s 0 then 3 else 4

theorem specialist (s : View) (k : Nat) (valid : k ≠ 0) (h : access s k = true) :
    rate s k = 2 := by simp [rate, h, valid]

theorem generic (s : View) (k : Nat) (h : access s k = false) (g : access s 0 = true) :
    rate s k = 3 := by simp [rate, h, g]

theorem ordinary (s : View) (k : Nat) (h : access s k = false) (g : access s 0 = false) :
    rate s k = 4 := by simp [rate, h, g]

theorem noHome (s : View) (k : Nat) (h : s.homes = []) :
    rate s k = 4 := by simp [rate, access, controls, h]

def parties (s : View) (caller : Nat) (d : Deal) : Bool :=
  s.trading && caller == s.active && d.actor == caller && caller != 0 &&
  s.living.contains caller && d.peer != caller

def terms (s : View) (d : Deal) : Bool :=
  d.give != 0 && d.take != 0 && d.give != d.take &&
  s.enabled.contains d.give && s.enabled.contains d.take &&
  0 < d.pay && 0 < d.receive

def partner (s : View) (d : Deal) : Bool :=
  if d.peer == 0 then d.pay == rate s d.give && d.receive == 1
  else s.living.contains d.peer && !(s.used.contains d.peer) && decide (s.assent = some d)

def canSettle (s : View) (caller : Nat) (d : Deal) : Bool :=
  d.revision == s.revision && parties s caller d && terms s d && partner s d &&
  d.pay <= s.stock.myGive && d.receive <= s.stock.theirTake

def transfer (b : Stock) (d : Deal) : Stock :=
  ⟨b.myGive - d.pay, b.myTake + d.receive, b.theirGive + d.pay, b.theirTake - d.receive⟩

def commit (s : View) (d : Deal) : View :=
  {s with
    revision := s.revision + 1
    assent := none
    stock := transfer s.stock d
    used := if d.peer == 0 then s.used else d.peer :: s.used}

def settle (s : View) (caller : Nat) (d : Deal) : View :=
  if canSettle s caller d then commit s d else s

theorem refusal (s : View) (c : Nat) (d : Deal) (h : canSettle s c d = false) :
    settle s c d = s := by simp [settle, h]

theorem stale (s : View) (c : Nat) (d : Deal) (h : d.revision ≠ s.revision) :
    settle s c d = s := by simp [settle, canSettle, h]

theorem unfunded (s : View) (c : Nat) (d : Deal)
    (h : s.stock.myGive < d.pay ∨ s.stock.theirTake < d.receive) :
    settle s c d = s := by
  apply refusal
  rcases h with h | h <;> simp [canSettle, Nat.not_le.mpr h]

theorem consent (s : View) (c : Nat) (d : Deal) (p : d.peer ≠ 0)
    (h : s.assent ≠ some d) : settle s c d = s := by
  simp [settle, canSettle, partner, p, h]

theorem exactPrice (s : View) (c : Nat) (d : Deal) (p : d.peer = 0)
    (h : canSettle s c d = true) : d.pay = rate s d.give ∧ d.receive = 1 := by
  simp [canSettle, partner, p] at h
  exact h.1.1.2

theorem noRepeatPartner (s : View) (c : Nat) (d : Deal) (p : d.peer ≠ 0)
    (h : d.peer ∈ s.used) : settle s c d = s := by
  simp [settle, canSettle, partner, p, h]

theorem once (s : View) (c : Nat) (d : Deal) :
    settle (settle s c d) c d = settle s c d := by
  cases h : canSettle s c d with
  | false => simp [settle, h]
  | true =>
    have rev : d.revision = s.revision := by
      simp [canSettle] at h
      exact h.1.1.1.1.1
    apply stale
    simp [settle, h, commit, rev]

theorem conservation (s : View) (c : Nat) (d : Deal) :
    let b := (settle s c d).stock
    b.myGive + b.theirGive = s.stock.myGive + s.stock.theirGive ∧
    b.myTake + b.theirTake = s.stock.myTake + s.stock.theirTake := by
  cases h : canSettle s c d with
  | false => simp [settle, h]
  | true =>
    simp [settle, h, commit, transfer]
    simp [canSettle] at h
    omega

theorem completed (s : View) (c : Nat) (d : Deal) (h : canSettle s c d = true) :
    (settle s c d).stock = transfer s.stock d ∧
    (settle s c d).revision = s.revision + 1 ∧ (settle s c d).assent = none := by
  simp [settle, h, commit]

theorem bankConsumes (s : View) (c : Nat) (d : Deal) (p : d.peer = 0)
    (h : canSettle s c d = true) :
    let b := (settle s c d).stock
    b.myGive + b.myTake < s.stock.myGive + s.stock.myTake := by
  have price := exactPrice s c d p h
  have floor : rate s d.give ≥ 2 := by
    unfold rate
    split
    · omega
    · split <;> omega
  simp [settle, h, commit, transfer]
  simp [canSettle] at h
  omega

theorem recordedPeer (s : View) (c : Nat) (d : Deal) (p : d.peer ≠ 0)
    (h : canSettle s c d = true) :
    d.peer ∈ (settle s c d).used := by simp [settle, h, commit, p]

end Trading
