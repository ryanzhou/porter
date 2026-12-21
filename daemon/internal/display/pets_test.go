package display

import (
	"bytes"
	"fmt"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestMealPictures(t *testing.T) {
	out := os.Getenv("PORTER_EPD_PREVIEWS")
	save := func(name string, b []byte) {
		if out != "" {
			if err := os.WriteFile(filepath.Join(out, "play-pets-"+name+".png"), b, 0o644); err != nil {
				t.Error(err)
			}
		}
	}
	for i, p := range Pets {
		// Every number of every food stays inside its bubble: the paper
		// between the bubble and what is below it is empty.
		for want := 1; want <= 10; want++ {
			img := MealPicture(Meal{Pet: p, Want: want, Fed: i, Total: len(Pets)})
			for x := 300; x < W; x++ {
				if img.GrayAt(x, 194).Y < 0x80 {
					t.Fatalf("%d %s leave the bubble", want, p.Foods)
				}
			}
			save(fmt.Sprintf("%s-%02d", p.Name, want), EncodePNG(img))
		}
		save(p.Name+"-burp", EncodePNG(MealPicture(Meal{Pet: p, Mood: Burp, Want: 5, Total: len(Pets)})))
		save(p.Name+"-yum", EncodePNG(MealPicture(Meal{Pet: p, Mood: Happy, Fed: i + 1, Total: len(Pets)})))
	}
	save("party", EncodePNG(FullPicture(Pets)))
}

// For the phone there is nothing around a pet or its food, and colour
// inside.
func TestPetStickers(t *testing.T) {
	check := func(name string, b []byte, inside color.RGBA) {
		pic, err := png.Decode(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		side, coloured := pic.Bounds().Dx(), 0
		for i := 0; i < side*side; i++ {
			x, y := i%side, i/side
			c := color.RGBAModel.Convert(pic.At(x, y)).(color.RGBA)
			if c == inside {
				coloured++
			}
			if c.A != 0 && (x == 0 || y == 0 || x == side-1 || y == side-1) {
				t.Fatalf("%s reaches the edge at %d, %d", name, x, y)
			}
		}
		if coloured < side*side/20 {
			t.Errorf("%s has %d pixels of colour: it leaks", name, coloured)
		}
	}
	for _, p := range Pets {
		for mood := Hungry; mood <= Burp; mood++ {
			check(p.Name, PetSticker(p, mood, 400), p.coat)
		}
		check(p.Food, FoodSticker(p, 200), p.colour)
	}
}
