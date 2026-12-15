package pdfreader

import "testing"

func TestGroupText(t *testing.T) {
	size := float32(10)
	part := func(text string, x, y float64) fragment {
		return fragment{Row{Page: 1, Type: "text", Text: text, MinX: x, MaxX: x + 9, MinY: y, MaxY: y + 10, FontSize: &size}, point{x, y}, 10}
	}
	parts := []fragment{part("下", 10, 10), part("年", 35, 40), part("和", 20, 40.2), part("令", 10, 40), part("7", 30, 40), part("左", 10, 25), part("右", 20, 25), part("遠", 70, 25)}
	parts[4].MaxX = 34
	lines := []Row{{Type: "line", MinX: 19.5, MaxX: 19.5, MinY: 20, MaxY: 37}}
	got := groupText(parts, lines)
	want := []string{"令和7年", "左", "右", "遠", "下"}
	if len(got) != len(want) {
		t.Fatalf("unexpected groups: %+v", got)
	}
	for i, text := range want {
		if got[i].Text != text {
			t.Errorf("group %d: got %q, want %q", i, got[i].Text, text)
		}
	}
	if got[0].MinX != 10 || got[0].MaxX != 44 || got[0].MinY != 40 || got[0].MaxY != 50.2 {
		t.Errorf("combined bounds: %+v", got[0])
	}
}
