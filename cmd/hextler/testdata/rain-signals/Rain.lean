-- specscore:formalizes feature/progress-cards#req:rain-signal
inductive Decision where | signalled | spent | wrongTime
  deriving DecidableEq

def step (ready cloud action : Bool) : Decision :=
  if !ready then .spent else if cloud then (if action then .signalled else .wrongTime) else if action then .wrongTime else .signalled

def next (r c a : Bool) := r && step r c a != .signalled

theorem success (r c a : Bool) : step r c a = .signalled ↔ r ∧ ((c ∧ a) ∨ (¬ c ∧ ¬ a)) := by
  cases r <;> cases c <;> cases a <;> simp [step]

theorem rejection (r c a : Bool) : step r c a ≠ .signalled → next r c a = r := by
  cases r <;> cases c <;> cases a <;> simp [next, step]

theorem once (r c a : Bool) : step r c a = .signalled → step (next r c a) c a = .spent := by
  cases r <;> cases c <;> cases a <;> simp [next, step]

#print axioms success
#print axioms rejection
#print axioms once

def slot (ready : Bool) := if ready then "ready" else "spent"

def main : IO Unit := do
  for c in [true, false] do
    for a in [true, false] do
      let card := if c then "cloud-call" else "clear-skies"
      let phase := if a then "action" else "before-roll"
      for r in [true, false] do
        let result := step r c a
        let message := match result with
          | .signalled => "signalled"
          | .spent => "spent"
          | .wrongTime => "wrong-time"
        let event := if result == .signalled then
          s!"|progress-cards#req:rain-signal weather.signalled {card} {phase}" else ""
        IO.println s!"{card} {phase} {slot r}|{message}|{slot (next r c a)}{event}"
