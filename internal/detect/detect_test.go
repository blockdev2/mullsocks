package detect

import "testing"

func TestParse(t *testing.T) {
	out := "Brave\tC:\\Program Files\\Brave\\brave.exe\t\r\n" +
		"Discord\tC:\\Users\\x\\AppData\\Local\\Discord\\Update.exe\t--processStart Discord.exe\n" +
		"Uninstall Brave\tC:\\Program Files\\Brave\\unins000.exe\t\n" +
		"Some updater\tC:\\x\\Update.exe\t--checkonly\n" +
		"Notepad\tC:\\Windows\\System32\\notepad.exe\t\n" +
		"Brave copy\tC:\\Program Files\\Brave\\BRAVE.exe\t\n"
	got := dedupe(parse(out))
	want := []Program{
		{"Brave", `C:\Program Files\Brave\brave.exe`},
		{"Discord", `C:\Users\x\AppData\Local\Discord\app-*\Discord.exe`},
	}
	if len(got) != len(want) {
		t.Fatalf("%+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%d: %+v", i, got[i])
		}
	}
}
