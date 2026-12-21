package display

import (
	"bytes"
	"image/color"
	"image/png"
	"testing"
)

// Every part has its outline at the same two places at a cut, so that any
// head fits any body, and any body any legs.
func TestMonsterPartsMeet(t *testing.T) {
	const side = 400
	u := func(x float64) int { return int(x * side / 100) }
	names := map[string]bool{}
	inside := color.RGBA{250, 200, 100, 255}
	for part := range monsterParts {
		if len(monsterParts[part]) != MonsterChoices {
			t.Fatalf("part %d: %d choices", part, len(monsterParts[part]))
		}
		for i, p := range monsterParts[part] {
			if p.name == "" || names[p.name] {
				t.Errorf("part %d, %d: name %q", part, i, p.name)
			}
			names[p.name] = true
			img := monsterCut(part, i, side)
			b := img.Bounds()
			check := func(y int, x0, x1 float64) {
				for _, x := range []float64{x0, x1} {
					if img.GrayAt(u(x), y).Y >= 0x80 {
						t.Errorf("%s has no outline at %v where it is cut", p.name, x)
					}
				}
				// Nothing beside it, or it would end in thin air.
				for _, x := range []float64{x0 - 5, x1 + 5} {
					if img.GrayAt(u(x), y).Y < 0x80 && p.name != "do" && p.name != "za" {
						t.Errorf("%s has ink beside the cut at %v", p.name, x)
					}
				}
			}
			if part != MonsterHead {
				check(b.Min.Y, map[int]float64{MonsterBody: neckLeft, MonsterLegs: waistLeft}[part], map[int]float64{MonsterBody: neckRight, MonsterLegs: waistRight}[part])
			}
			if part != MonsterLegs {
				check(b.Max.Y-1, map[int]float64{MonsterHead: neckLeft, MonsterBody: waistLeft}[part], map[int]float64{MonsterHead: neckRight, MonsterBody: waistRight}[part])
			}
			// For the phone: nothing around it, its colour inside, even
			// where an arm and the body meet.
			pic, err := png.Decode(bytes.NewReader(MonsterPart(part, i, side, inside)))
			if err != nil {
				t.Fatal(err)
			}
			coloured := 0
			for y := 0; y < pic.Bounds().Dy(); y++ {
				if _, _, _, a := pic.At(0, y).RGBA(); a != 0 {
					t.Errorf("%s reaches the edge at %d", p.name, y)
					break
				}
				for x := 0; x < side; x++ {
					if color.RGBAModel.Convert(pic.At(x, y)) == inside {
						coloured++
					}
				}
			}
			if n := coloured; n < side*side/100 && p.name != "fi" && p.name != "Fuz" {
				t.Errorf("%s has %d pixels of colour: it leaks", p.name, n)
			}
		}
	}
}
