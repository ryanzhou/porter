package display

import (
	"image"
	"os"
	"path/filepath"
	"testing"
)

func TestQuestPictures(t *testing.T) {
	land := func(s string) (g [MapCells]bool) {
		for i, r := range s {
			g[i] = r == '.'
		}
		return g
	}
	pics := map[string]*image.Gray{
		"forest": NewScenery("forest", land("............................")).Picture([MapCells]string{
			0: "dragon", 3: "fir tree", 5: "pig", 6: "cave", 9: "tree", 11: "strawberry", 15: "fir tree", 18: "rabbit", 20: "fir tree", 22: "gem", 26: "mushroom"}, "cat", 8),
		"caves": NewScenery("caves", land("..#....#.....#..##......#...")).Picture([MapCells]string{
			0: "way back", 6: "way on", 9: "hole", 12: "hole", 14: "gem", 19: "cow", 22: "hole", 27: "carrot"}, "cat", 1),
		"sea": NewScenery("sea", land("...###.###.##..##.##########")).Picture([MapCells]string{
			0: "way back", 4: "rock", 5: "whirlpool", 6: "gem", 13: "crab", 12: "rock", 20: "rock", 17: "penguin", 23: "whirlpool", 27: "castle"}, "cat", 18),
		"castle": NewScenery("castle", land("..#..#...#..#...........#..#")).Picture([MapCells]string{
			0: "way back", 16: "door", 19: "door", 20: "baby dragon", 4: "gem"}, "cat", 15),
		"count":  CountPicture([]string{"cat", "", "dog", "cat", "cat", "frog", "cat", "", "cat", "dog", "cat", "frog", "", "cat", "dog"}),
		"next":   NextPicture([]string{"cat", "apple", "key", "cat", "apple"}),
		"order":  OrderPicture([]string{"cat", "apple", "key", "rocket"}),
		"order3": OrderPicture([]string{"cat", "apple", "key"}),
		"shadow": ShadowPicture("elephant"),
		"ropes":  RopesPicture([]string{"cat", "dog", "pig", "frog"}, []int{2, 0, 3, 1}, []int{1, 3, 0, 2}, 1),
		"ropes3": RopesPicture([]string{"cat", "dog", "pig"}, []int{2, 0, 1}, []int{0, 2, 1}, 2),
		"ask":    AskPicture(),
		"home":   HomePicture("cat", 5, 7),
		"baby":   AnimalPicture("baby dragon", 280),
	}
	for name, p := range pics {
		ink := 0
		for _, v := range p.Pix {
			if v < 0x80 {
				ink++
			}
		}
		if ink < 2000 {
			t.Errorf("%s is nearly empty", name)
		}
		if out := os.Getenv("PORTER_EPD_PREVIEWS"); out != "" {
			if err := os.WriteFile(filepath.Join(out, "quest-"+name+".png"), EncodePNG(p), 0o644); err != nil {
				t.Error(err)
			}
		}
	}
	// A shadow gives nothing away but the shape.
	face, shadow := AnimalPicture("panda", 236), ShadowPicture("panda")
	for y := range 236 {
		for x := range 236 {
			if face.GrayAt(x, y).Y < 0x80 && shadow.GrayAt(22+x, 22+y).Y >= 0x80 {
				t.Fatal("the shadow has a hole")
			}
		}
	}
}
