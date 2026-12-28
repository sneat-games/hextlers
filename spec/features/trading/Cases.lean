import Trading
open Trading Lean

def base : View :=
  ⟨7, 1, true, [1,2,3], [1,2,3], [], [], [], none, ⟨8,3,5,4⟩⟩

def bank : Deal := ⟨7, 1, 0, 1, 4, 2, 1⟩
def player : Deal := ⟨7, 1, 2, 1, 1, 2, 2⟩
def agreed : View := {base with assent := some player}

-- The expected rate or admission is independent of the functions under test.
def check (s : View) (c : Nat) (d : Deal) (price : Nat) (ok : Bool) : IO Unit := do
  let allowed := canSettle s c d
  let actual := rate s d.give
  let result := settle s c d
  unless actual == price && allowed == ok do
    throw (IO.userError s!"unexpected decision for {toJson d}")
  let wanted := Json.arr #[toJson actual, toJson allowed, toJson result]
  IO.println (Json.arr #[toJson s, toJson c, toJson d, wanted]).compress

def main : IO Unit := do
  let genericPort : Port := ⟨8,9,0⟩
  let woodPort : Port := ⟨9,10,1⟩
  let stonePort : Port := ⟨9,10,2⟩
  let maps : List (List Port × Nat) := [
    ([],4), ([stonePort],4), ([genericPort],3), ([woodPort],2),
    ([genericPort,woodPort],2), ([woodPort,genericPort,woodPort],2)]
  for (ports, best) in maps do
    for owner in [1,2] do
      for level in [0,1,2,3] do
        let s := {base with ports := ports, homes := [⟨9,owner,level⟩]}
        let price := if owner == 1 && level > 0 then best else 4
        for n in List.range 6 do
          for m in List.range 3 do
            check s 1 {bank with pay := n, receive := m} price (n == price && m == 1)
  let coast := {base with ports := [woodPort], homes := [⟨10,1,2⟩]}
  check coast 1 {bank with pay := 2} 2 true
  check {coast with homes := []} 1 {bank with pay := 2} 4 false
  check {coast with homes := [⟨7,1,2⟩]} 1 {bank with pay := 2} 4 false
  check {base with stock := ⟨4,0,0,0⟩} 1 bank 4 false
  check {base with stock := ⟨3,0,0,1⟩} 1 bank 4 false
  check {base with stock := ⟨4,0,0,1⟩} 1 bank 4 true
  check base 1 {bank with pay := 8, receive := 2} 4 false
  check base 1 {bank with take := 1} 4 false
  check base 1 {bank with take := 4} 4 false
  check base 1 {bank with give := 0} 4 false
  check {coast with ports := [genericPort], homes := [⟨8,1,1⟩]} 1 {bank with give := 0} 3 false
  check base 1 {bank with give := 3} 4 true
  check agreed 1 player 4 true
  check {agreed with used := [3]} 1 player 4 true
  for bad in [{player with pay := 0}, {player with receive := 0},
              {player with actor := 3}, {player with give := 4}] do
    check {base with assent := some bad} 1 bad 4 false
  check base 1 player 4 false
  check agreed 2 player 4 false
  check {agreed with active := 3} 1 player 4 false
  check {agreed with trading := false} 1 player 4 false
  check {agreed with living := [1,3]} 1 player 4 false
  check {agreed with living := [2,3]} 1 player 4 false
  check {agreed with stock := ⟨0,3,5,4⟩} 1 player 4 false
  check {agreed with stock := ⟨8,3,5,1⟩} 1 player 4 false
  check {agreed with revision := 8} 1 player 4 false
  check agreed 1 {player with receive := 1} 4 false
  check agreed 1 {player with peer := 3} 4 false
  let self := {player with peer := 1}
  check {base with assent := some self} 1 self 4 false
  let after := settle agreed 1 player
  check after 1 player 4 false
  let reverse := {player with revision := 8, give := 2, take := 1, pay := 2, receive := 1}
  let again := {after with assent := some reverse, stock := ⟨5,7,2,6⟩}
  check again 1 reverse 4 false
  check {again with used := []} 1 reverse 4 true
