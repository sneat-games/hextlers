package match

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

// specscore:verifies feature/free-play#ac:island
// Count physical neighbours by shared vertices, independently of the policy's
// tip indices and its deterministic number repairs.
func TestIslandOptions(t *testing.T) {
	for _, mode := range []string{"standard", "expansion"} {
		for _, iron := range []bool{false, true} {
			s, err := WithPacks(false, true, iron)
			if err != nil {
				t.Fatal(err)
			}
			prefix := fmt.Sprintf(`["%s","off",4,"place",12,`, mode)
			fixed := *s
			base := run(t, &fixed, "start", prefix+`["center",0,-1]]`)
			check := func(policy string, ordinal, resource, target int) {
				t.Helper()
				game := *s
				x := run(t, &game, "start", prefix+fmt.Sprintf(`["%s",%d,%d]]`, policy, ordinal, resource))
				if len(x.Terrain) != 19 || len(x.Odds) != 19 || len(x.Tiles) != 19 || x.Opening != 1 {
					t.Fatal("bad opening", x.Terrain)
				}
				expected := map[int]int{0: 4, 1: 3, 2: 3, 4: 4, 5: 4}
				labels := []int{2, 3, 3, 4, 4, 5, 5, 6, 6, 8, 8, 9, 9, 10, 10, 11, 11, 12}
				special := resource
				if iron {
					special = 3
				}
				pip := 0
				if iron {
					pip = 7
				} else if special >= 0 {
					pip = 5
				}
				expected[special]++
				checkRelocation(t, base, x, target, special, pip)
				labels = append(labels, pip)
				slices.Sort(labels)
				counts := map[int]int{}
				var pips []int
				if !slices.Equal(x.Terrain[target], []int{special, pip}) {
					t.Fatal(policy, ordinal, resource, target, x.Terrain)
				}
				if len(x.Farms) != 19 || (mode == "expansion" && len(x.Guilds) != 19) || (mode == "standard" && len(x.Guilds) != 0) {
					t.Fatal("overlay dimensions")
				}
				for i, row := range x.Terrain {
					kind, number := row[0], row[1]
					counts[kind]++
					pips = append(pips, number)
					ways := 0
					for a := 1; a <= 6; a++ {
						if number-a >= 1 && number-a <= 6 {
							ways++
						}
					}
					if x.Odds[i] != ways || (kind == -1) != (number == 0) {
						t.Fatal("odds", i, row)
					}
					if mode == "expansion" {
						guild := map[int]int{-1: -1, 0: 0, 1: 1, 2: -1, 3: -1, 4: -1, 5: 2}[kind]
						if x.Guilds[i] != guild {
							t.Fatal("stale city guild", policy, ordinal, i, kind, x.Guilds[i])
						}
					}
					neighbours := 0
					for j, tile := range x.Tiles {
						if i == j {
							continue
						}
						common := 0
						for _, v := range tile {
							if slices.Contains(x.Tiles[i], v) {
								common++
							}
						}
						if common != 2 {
							continue
						}
						neighbours++
						other := x.Terrain[j][1]
						if number == other || (number == 6 || number == 8) && (other == 6 || other == 8) {
							t.Fatal("adjacent tokens", policy, ordinal, iron, i, j, x.Terrain)
						}
					}
					if policy == "corner" && i == target && neighbours != 3 {
						t.Fatal("not a tip", target)
					}
				}
				slices.Sort(pips)
				if !maps.Equal(counts, expected) || !slices.Equal(pips, labels) {
					t.Fatal("inventory", x.Terrain)
				}
			}
			for i := range 19 {
				check("random", i, -1, i)
			}
			for i, k := range []int{0, 2, 7, 11, 16, 18} {
				check("corner", i, -1, k)
			}
			check("center", 0, -1, 9)
			if !iron {
				for _, k := range []int{0, 1, 2, 4, 5} {
					check("replace", 0, k, 9)
				}
			}
			for _, arg := range []string{`null`, `[]`, `["center",0]`, `["random",-1,-1]`, `["random",19,-1]`,
				`["corner",6,-1]`, `["corner",true,-1]`, `["center",1,-1]`, `["center",0,1]`, `["random",0,1]`,
				`["other",0,-1]`, `["replace",1,1]`, `["replace",0,3]`, `["replace",0,6]`, `["replace",0,-1]`,
				`["replace",0,true]`, `["replace",0,1,3]`} {
				bad(t, s, "start", prefix+arg+"]")
			}
			if iron {
				bad(t, s, "start", prefix+`["replace",0,1]]`)
			}
		}
	}
}

// Independently search the actual graph for the first legal repair. Comparing
// just the two histograms would miss unrelated terrain or number exchanges.
func checkRelocation(t *testing.T, base, got snapshot, target, special, pip int) {
	t.Helper()
	var edges [][2]int
	var resources, numbers []int
	for i, tile := range base.Tiles {
		resources = append(resources, base.Terrain[i][0])
		numbers = append(numbers, base.Terrain[i][1])
		for j := 0; j < i; j++ {
			shared := 0
			for _, v := range base.Tiles[j] {
				if slices.Contains(tile, v) {
					shared++
				}
			}
			if shared == 2 {
				edges = append(edges, [2]int{i, j})
			}
		}
	}
	resources[9], resources[target] = resources[target], special
	numbers[9], numbers[target] = numbers[target], pip
	valid := func() bool {
		for _, edge := range edges {
			a, b := numbers[edge[0]], numbers[edge[1]]
			if a == b || a == 6 && b == 8 || a == 8 && b == 6 {
				return false
			}
		}
		return true
	}
	if !valid() {
	search:
		for i := range numbers {
			for j := i + 1; j < len(numbers); j++ {
				if i == target || j == target {
					continue
				}
				numbers[i], numbers[j] = numbers[j], numbers[i]
				if valid() {
					break search
				}
				numbers[i], numbers[j] = numbers[j], numbers[i]
			}
		}
	}
	for i, row := range got.Terrain {
		if row[0] != resources[i] || row[1] != numbers[i] {
			t.Fatalf("special tile %d at %d, tile %d got %v, want [%d %d]", special, target, i, row, resources[i], numbers[i])
		}
	}
}

// specscore:verifies feature/local-match#ac:dealt
// The host passes a dealt island through unchanged in every combination of packs.
func TestDealtIsland(t *testing.T) {
	const tiles = `[[5,4],[1,6],[2,3],[4,10],[0,11],[4,4],[0,9],[0,8],[5,12],[2,5],[1,11],[5,6],[4,9],[1,10],[4,3],[2,5],[0,2],[5,8],[-1,0]]`
	for _, mode := range []string{"standard", "expansion"} {
		for _, farm := range []bool{false, true} {
			for _, iron := range []bool{false, true} {
				s, err := WithPacks(false, farm, iron)
				if err != nil {
					t.Fatal(err)
				}
				start := func(tiles string) string {
					return fmt.Sprintf(`["%s","off",4,"place",12,["dealt",%s,[-1,-1,4,-1,1,0,-1,2,5]]]`, mode, tiles)
				}
				game := *s
				x := run(t, &game, "start", start(tiles))
				want := tiles
				if iron {
					want = strings.Replace(tiles, "[-1,0]", "[3,7]", 1)
				}
				if got := strings.ReplaceAll(fmt.Sprint(x.Terrain), " ", ","); got != want {
					t.Fatal(mode, farm, iron, got)
				}
				if mode == "expansion" {
					// New games also carry the longest goal and all three decks.
					deck := "[17,16,15,14,13,12,11,10,9,8,7,6,5,4,3,2,1,0]"
					full := strings.Replace(strings.TrimSuffix(start(tiles), "]"), "12", `{"untilWon":30}`, 1) + ",[" + deck + "," + deck + "," + deck + "]]"
					placed := *s
					if _, err := placed.StartLive(full); err != nil {
						t.Fatal("with decks", farm, iron, len(full), err)
					}
				}
				bad := *s
				if _, err := bad.Run("start", start(strings.Replace(tiles, "[5,4]", "[5,6]", 1))); err == nil {
					t.Fatal("accepted an illegal island")
				}
			}
		}
	}
}
