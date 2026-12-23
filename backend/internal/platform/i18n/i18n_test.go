package i18n

import (
	"testing"
	"time"
)

func TestText(t *testing.T) {
	text := Text{ID: "%d tugas", EN: "%d tasks"}
	for locale, want := range map[string]string{"id": "2 tugas", "en": "2 tasks", "": "2 tugas", "fr": "2 tugas"} {
		if got := text.In(locale, 2); got != want {
			t.Errorf("In(%q) = %q, want %q", locale, got, want)
		}
	}
	if got := (Text{ID: "100%", EN: "100%"}).In("id"); got != "100%" {
		t.Errorf("without arguments = %q", got)
	}
	one, other := Text{ID: "%d tugas", EN: "%d task"}, Text{ID: "%d tugas", EN: "%d tasks"}
	for n, want := range map[int]string{0: "0 tasks", 1: "1 task", 2: "2 tasks"} {
		if got := Count("en", n, one, other); got != want {
			t.Errorf("Count(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestDates(t *testing.T) {
	wantID := []string{
		"Jumat, 1 Januari|1 Jan", "Senin, 1 Februari|1 Feb", "Senin, 1 Maret|1 Mar", "Kamis, 1 April|1 Apr",
		"Sabtu, 1 Mei|1 Mei", "Selasa, 1 Juni|1 Jun", "Kamis, 1 Juli|1 Jul", "Minggu, 1 Agustus|1 Agu",
		"Rabu, 1 September|1 Sep", "Jumat, 1 Oktober|1 Okt", "Senin, 1 November|1 Nov", "Rabu, 1 Desember|1 Des",
	}
	wantEN := []string{
		"Friday, 1 January|1 Jan", "Monday, 1 February|1 Feb", "Monday, 1 March|1 Mar", "Thursday, 1 April|1 Apr",
		"Saturday, 1 May|1 May", "Tuesday, 1 June|1 Jun", "Thursday, 1 July|1 Jul", "Sunday, 1 August|1 Aug",
		"Wednesday, 1 September|1 Sep", "Friday, 1 October|1 Oct", "Monday, 1 November|1 Nov", "Wednesday, 1 December|1 Dec",
	}
	for i := range 12 {
		date := time.Date(2027, time.Month(i+1), 1, 0, 0, 0, 0, time.UTC)
		if got := Date("id", date) + "|" + ShortDate("id", date); got != wantID[i] {
			t.Errorf("id %d = %q, want %q", i+1, got, wantID[i])
		}
		if got := Date("en", date) + "|" + ShortDate("en", date); got != wantEN[i] {
			t.Errorf("en %d = %q, want %q", i+1, got, wantEN[i])
		}
	}
}

func TestDecimal(t *testing.T) {
	for _, test := range []struct {
		locale string
		value  float64
		want   string
	}{{"id", 3.8, "3,8"}, {"en", 3.8, "3.8"}, {"id", 4, "4,0"}} {
		if got := Decimal(test.locale, test.value); got != test.want {
			t.Errorf("Decimal(%q, %v) = %q, want %q", test.locale, test.value, got, test.want)
		}
	}
}
