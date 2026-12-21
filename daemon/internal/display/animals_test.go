package display

import (
	"testing"
)

// Every animal is drawn, whole, and unlike the others.
func TestAnimals(t *testing.T) {
	seen := map[string]string{}
	for _, name := range Animals {
		const side = 200
		img := AnimalPicture(name, side)
		if img == nil {
			t.Fatalf("no drawing of a %s", name)
		}
		ink := 0
		for i, v := range img.Pix {
			if v != 0 && v != 0xFF {
				t.Fatalf("%s is not in black and white", name)
			}
			if v == 0 {
				ink++
			}
			if x, y := i%side, i/side; v == 0 && (x == 0 || y == 0 || x == side-1 || y == side-1) {
				t.Errorf("%s reaches the edge at %d, %d", name, x, y)
				break
			}
		}
		if ink < side*side/20 || ink > side*side*7/10 {
			t.Errorf("%s: %d pixels of ink", name, ink)
		}
		if other := seen[string(img.Pix)]; other != "" {
			t.Errorf("%s looks like %s", name, other)
		}
		seen[string(img.Pix)] = name
	}
	if AnimalPicture("dragon", 100) != nil || len(drawings) != len(Animals) {
		t.Error("the list of animals and the drawings differ")
	}
}
