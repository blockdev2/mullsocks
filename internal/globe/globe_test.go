package globe

import "testing"

func TestLandMask(t *testing.T) {
	land := map[string][2]float64{"Frankfurt": {50.11, 8.68}, "Sao Paulo": {-23.53, -46.63}, "Tokyo": {35.69, 139.75}, "Sydney": {-33.86, 151.2}, "New York": {40.73, -73.94}, "Nairobi": {-1.29, 36.82}}
	sea := map[string][2]float64{"mid Atlantic": {0, -30}, "mid Pacific": {0, -150}, "Indian Ocean": {-20, 80}}
	for n, c := range land {
		if !IsLand(c[0], c[1]) {
			t.Errorf("%s should be land", n)
		}
	}
	for n, c := range sea {
		if IsLand(c[0], c[1]) {
			t.Errorf("%s should be sea", n)
		}
	}
}

func TestRenderCentresMarker(t *testing.T) {
	p := Render(40, 20, 50.11, 8.68, 50.11, 8.68)
	if !p.MarkOK || p.MarkX != 20 || p.MarkY != 10 {
		t.Fatalf("marker not at centre: %+v", p)
	}
	if q := Render(40, 20, 50.11, 8.68, -50.11, -171.32); q.MarkOK {
		t.Fatal("antipode must be hidden")
	}
	landCells := 0
	for _, row := range p.Kinds {
		for _, k := range row {
			if k == Land {
				landCells++
			}
		}
	}
	if landCells < 50 { // Europe/Africa side is mostly land
		t.Fatalf("only %d land cells", landCells)
	}
	if p.Kinds[0][0] != Empty {
		t.Fatal("corner should be space")
	}
}
