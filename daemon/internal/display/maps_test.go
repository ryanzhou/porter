package display

import (
	"bytes"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// Everything the games use is there, stays off the edge of its square,
// and on a phone is filled with its own colour.
func TestStickers(t *testing.T) {
	names := append([]string{}, Animals...)
	for name := range drawings {
		names = append(names, name)
	}
	for _, name := range names {
		if colours[name].A == 0 && name != "hole" && name != "whirlpool" && len(name) != len("footprints-0") {
			t.Errorf("%s has no colour", name)
		}
		pic, err := png.Decode(bytes.NewReader(Sticker(name, 200)))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		coloured := 0
		for i := range 200 * 200 {
			x, y := i%200, i/200
			c := color.RGBAModel.Convert(pic.At(x, y)).(color.RGBA)
			if c == colours[name] {
				coloured++
			}
			if c.A != 0 && (x == 0 || y == 0 || x == 199 || y == 199) {
				t.Errorf("%s reaches the edge at %d, %d", name, x, y)
				break
			}
		}
		if colours[name].A != 0 && coloured < 200*200/50 {
			t.Errorf("%s has %d pixels of colour: it leaks", name, coloured)
		}
	}
	if Sticker("unicorn", 200) != nil {
		t.Error("a picture of a unicorn")
	}
}

func TestMaps(t *testing.T) {
	out := os.Getenv("PORTER_EPD_PREVIEWS")
	save := func(name string, b []byte) {
		if out != "" {
			if err := os.WriteFile(filepath.Join(out, "play-"+name+".png"), b, 0o644); err != nil {
				t.Error(err)
			}
		}
	}
	var land [MapCells]bool
	for i := range land {
		land[i] = i != 0 && i != 6 && i != 21 && i != 27 && i != 13 && i != 3 && i != 22
	}
	island := NewIsland(land)
	// The middle of a square is sand where there is land and sea where
	// there is none.
	for i, is := range land {
		x, y := mapX+i%MapCols*mapCell+mapCell/2, mapY+i/MapCols*mapCell+mapCell/2
		if v := island.base.GrayAt(x, y).Y; (v == 0xFF) != is || (v == seaPaper) == is {
			t.Errorf("square %d: land %v, drawn %#x", i, is, v)
		}
	}
	var things [MapCells]string
	things[1], things[9], things[18], things[26], things[11], things[4] = "palm tree", "cave", "shipwreck", "volcano", "hole", "crab"
	for i, c := range []int{2, 5, 7, 8, 12, 14, 19, 25} {
		things[c] = Footprints(i)
	}
	things[16], things[10] = "key", "chest"
	save("island", EncodePNG(island.Picture(things)))
	save("island-sticker", island.Sticker())
	save("treasure", EncodePNG(TreasurePicture(3)))

	town := Town{1: "castle", 2: "tree", 5: "rocket", 7: "road", 8: "car", 9: "road", 10: "road", 11: "road", 12: "house", 13: "tower",
		14: "windmill", 17: "road", 16: "house", 18: "pond", 19: "dinosaur", 20: "cow", 24: "road", 23: "flower", 25: "tree"}
	for cell, want := range map[int]int{7: 2, 8: 2 | 8, 10: 2 | 4 | 8, 11: 8, 17: 1 | 4, 24: 1} {
		if got, ok := town.Roads(cell); got != want || !ok {
			t.Errorf("the road in square %d goes to %b, not %b", cell, got, want)
		}
	}
	if _, ok := town.Roads(1); ok {
		t.Error("a castle is a road")
	}
	save("town", EncodePNG(town.Picture(false)))
	save("town-framed", EncodePNG(town.Picture(true)))
	for n, l := range [][]string{{"cat", "?", "castle"}, {"car", "bone", "?", "owl"}, {"car", "bone", "frog", "owl", "shell"}, {"car", "bone", "frog", "owl", "shell", "rocket"}} {
		save("things-"+string(rune('3'+n)), EncodePNG(ThingsPicture(l)))
	}
	save("things-found", EncodePNG(FoundPicture("strawberry", 2, 5)))
	save("things-party", EncodePNG(PartyPicture([]string{"car", "bone", "frog", "castle", "shell"})))
}
