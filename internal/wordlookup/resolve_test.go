package wordlookup

import (
	"slices"
	"strings"
	"testing"

	"tgbot-skeleton/internal/models"
	"tgbot-skeleton/internal/spanishverbs"
	"tgbot-skeleton/internal/verbtraining"
)

func TestWordInContext(t *testing.T) {
	tests := []struct{ course, left, word, right, hint, lemma, surface string }{
		{"es", "ella", "ha", "sido amable", "", "ser", "ha sido"},
		{"es", "ella ha", "sido", "amable", "haber", "ser", "ha sido"},
		{"es", "", "HA SIDO", "", "", "ser", "ha sido"},
		{"es", "", "has", "escrito cartas", "", "escribir", "has escrito"},
		{"es", "hemos", "visto", "la luna", "", "ver", "hemos visto"},
		{"es", "", "hubieran", "dicho algo", "", "decir", "hubieran dicho"},
		{"es", "", "habrán", "abierto hoy", "", "abrir", "habrán abierto"},
		{"es", "", "se", "ha lavado", "", "lavarse", "se ha lavado"},
		{"es", "se ha", "lavado", "", "", "lavarse", "se ha lavado"},
		{"es", "", "he", "sido", "", "ser", "he sido"},
		{"es", "", "he", "sido", "haber", "ser", "he sido"},
		{"es", "ella", "está", "escribiendo ahora", "", "escribir", "está escribiendo"},
		{"es", "ella está", "escribiendo", "ahora", "", "escribir", "está escribiendo"},
		{"es", "han estado", "leyendo", "", "", "leer", "han estado leyendo"},
		{"es", "", "está", "cansado", "", "estar", "está"},
		{"es", "la", "veo", "", "", "ver", "veo"},
		{"es", "yo", "hubiese", "dicho algo", "", "decir", "hubiese dicho"},
		{"es", "nosotros hubiésemos", "comido", "", "", "comer", "hubiésemos comido"},
		{"es", "yo", "tuviese", "", "", "tener", "tuviese"},
		{"es", "", "vivo", "en Madrid", "", "vivir", "vivo"},
		{"es", "los", "jóvenes", "amables", "", "joven", "jóvenes"},
		{"es", "", "haber", "sido capaz", "", "ser", "haber sido"},
		{"es", "habiendo", "visto", "esto", "", "ver", "habiendo visto"},
		{"es", "", "hay", "pan", "", "haber", "hay"},
		{"es", "", "ha", "comida", "", "haber", "ha"},
		{"es", "", "ha", "sidos", "", "haber", "ha"},
		{"es", "", "ha", "habitación", "", "haber", "ha"},
		{"es", "", "ha", ", sido", "", "haber", "ha"},
		{"es", "yo", "visto", "a los niños", "", "vestir", "visto"},
		{"es", "he", "visto", "la película", "", "ver", "he visto"},
		{"es", "yo", "vivo", "aquí", "", "vivir", "vivo"},
		{"es", "él", "vino", "ayer", "", "venir", "vino"},
		{"es", "el", "vino", "tinto", "", "vino", ""},
		{"es", "", "entre", "amigos", "", "entre", ""},
		{"es", "", "para", "la casa", "", "para", ""},
		{"es", "", "antes", "de comer", "", "antes", ""},
		{"es", "las", "calles", "estrechas", "", "calle", "calles"},
		{"es", "las", "casas", "son", "", "casa", "casas"},
		{"es", "una", "cuenta", "bancaria", "", "cuenta", ""},
		{"es", "", "caminaron", "despacio", "", "caminar", "caminaron"},
		{"es", "", "fui", "", "", "", ""},
		{"es", "", "fui", "", "ir", "ir", "fui"},
		{"es", "", "esta", "", "", "esta", ""},
		{"es", "tú", "esta\u0301s", "bien", "", "estar", "estás"},
		{"en", "she", "has", "been kind", "", "be", "has been"},
		{"en", "she has", "been", "kind", "", "be", "has been"},
		{"en", "we", "have", "written letters", "", "write", "have written"},
		{"en", "it has", "been", "raining", "", "rain", "has been raining"},
		{"en", "", "went", "", "", "go", "went"},
		{"en", "", "children", "", "", "child", "children"},
		{"en", "", "was", "", "", "be", "was"},
		{"en", "", "is", "", "", "be", "is"},
		{"en", "", "ran", "", "", "run", "ran"},
		{"en", "", "read", "", "", "read", ""},
		{"en", "", "has", "coffee", "", "have", "has"},
		{"en", "", "table", "written", "", "table", ""},
		{"en", "", "accomplish", "", "", "accomplish", ""},
		{"en", "", "ha", "sido", "", "", ""},
		{"es", "", "thisworddoesnotexist", "", "", "", ""},
	}
	for _, tc := range tests {
		t.Run(tc.course+"_"+tc.left+"_"+tc.word+"_"+tc.right, func(t *testing.T) {
			m := Resolve(tc.course, tc.word, tc.left, tc.right, tc.hint)
			var surface string
			if m.Form != nil {
				surface = m.Form.Surface
			}
			if m.Lemma != tc.lemma || surface != tc.surface {
				t.Errorf("got %q / %q, want %q / %q", m.Lemma, surface, tc.lemma, tc.surface)
			}
		})
	}
}

func TestSpanishReadings(t *testing.T) {
	for _, tc := range []struct {
		word, left, person, tense string
		count                     int
	}{
		{"ha sido", "ella", "3", "pretérito perfecto", 1},
		{"había sido", "yo", "1", "pluscuamperfecto", 1},
		{"había sido", "ella", "3", "pluscuamperfecto", 1},
		{"había sido", "", "", "pluscuamperfecto", 2},
		{"vivimos", "nosotros", "1", "", 2},
	} {
		m := Resolve("es_ru", tc.word, tc.left, "", "")
		if m.Form == nil {
			t.Fatalf("missing %s", tc.word)
		}
		if len(m.Form.Readings) != tc.count {
			t.Errorf("%s %s: %+v", tc.left, tc.word, m.Form.Readings)
		}
		for _, r := range m.Form.Readings {
			if tc.person != "" && r.Person != tc.person || tc.tense != "" && r.Tense != tc.tense {
				t.Errorf("wrong reading %+v", r)
			}
		}
	}
	f := Resolve("es_ru", "sido", "ha", "", "").Form
	if f.Translation != "был / была / было" || f.Example == nil || !strings.Contains(f.Example.Text, "ha sido") || !strings.Contains(f.Markdown("ser"), "pretérito perfecto") {
		t.Fatalf("%+v", f)
	}
}

func TestTranslatedExamplesForEveryTop100Slot(t *testing.T) {
	d := dictionary("es_ru")
	for _, lemma := range spanishverbs.Freq100VerbLemmas {
		for _, scope := range verbtraining.ExpectedScopesV1 {
			tense, mood, _ := verbtraining.ParseScope(scope)
			for _, number := range []string{"singular", "plural"} {
				for _, person := range []string{"1", "2", "3"} {
					e := entry{lemma, Reading{Mood: mood, Tense: verbtraining.CanonicalTense(tense), Person: person, Number: number}}
					ex, ok := d.examples[e]
					if !ok || ex.Russian == "" || strings.Count(ex.Text, "_") != 1 {
						t.Fatalf("missing translated example %+v", e)
					}
				}
			}
		}
	}
}

func TestCompoundRoutingAndTrainingProtection(t *testing.T) {
	for _, s := range []string{"ha sido", "HAN DICHO", "se ha lavado"} {
		if !IsCompound("es_ru", s) {
			t.Errorf("lost %q", s)
		}
	}
	for _, s := range []string{"ha", "ha, sido", "ha sido amable", "ha ciudad", "han estado.", "nada más"} {
		if IsCompound("es_ru", s) {
			t.Errorf("unexpected dictionary route %q", s)
		}
	}
	if !IsCompound("en_ru", "has been") || IsCompound("en_ru", "ha sido") {
		t.Error("wrong course")
	}
	for _, s := range []string{"ser", "soy", "era", "fui", "ha sido", "hubieran sido"} {
		if !slices.Contains(ProtectedForms("es_ru", "ser"), s) {
			t.Errorf("unprotected %s", s)
		}
	}
	if !slices.Contains(ProtectedForms("en_ru", "to give up"), "gave up") {
		t.Error("unprotected phrasal verb")
	}
	if !slices.Contains(ProtectedForms("es_ru", "echar de menos"), "he echado de menos") {
		t.Error("unprotected Spanish expression")
	}
	if !slices.Contains(ProtectedForms("en_ru", "to go"), "went") {
		t.Error("irregular word remains clickable")
	}
}

func TestRussianGlossesAgreeWithNumberAndSubject(t *testing.T) {
	for _, tc := range []struct{ left, form, want string }{
		{"ella", "ha venido", "пришла"}, {"ellos", "han venido", "пришли"}, {"", "ha llegado", "пришёл / пришла / пришло"},
		{"tú", "has vuelto", "вернулся / вернулась"}, {"nosotros", "hemos encontrado", "нашли"},
		{"", "ha muerto", "умер / умерла / умерло"}, {"ella", "había nacido", "родилась"}, {"ellos", "han nacido", "родились"},
		{"él", "ha escrito", "написал"}, {"ella", "ha leído", "прочитала"}, {"", "han hecho", "сделали"},
	} {
		m := Resolve("es", tc.form, tc.left, "", "")
		if m.Form == nil || m.Form.Translation != tc.want {
			t.Errorf("%s %s: got %+v, want %s", tc.left, tc.form, m.Form, tc.want)
		}
	}
}

func TestBothClicksOnTop100PerfectForms(t *testing.T) {
	d := dictionary("es")
	slots := 0
	for _, lemma := range spanishverbs.Freq100VerbLemmas {
		for _, surface := range d.byLemma[lemma] {
			aux, participle, ok := strings.Cut(surface, " ")
			if !ok || aux == "haber" || aux == "habiendo" || strings.Contains(participle, " ") {
				continue
			}
			for _, click := range []struct{ surface, left, right string }{{aux, "", participle}, {participle, aux, ""}} {
				m := Resolve("es", click.surface, click.left, click.right, "")
				if m.Form == nil || m.Form.Surface != surface || m.Lemma != lemma {
					t.Fatalf("%s / %s: got %+v", lemma, surface, m)
				}
				if m.Form.Example == nil || !strings.Contains(strings.ToLower(m.Form.Example.Text), surface) {
					t.Fatalf("%s %s has no example of that surface: %+v", lemma, surface, m.Form)
				}
			}
			slots++
		}
	}
	if slots < 3000 {
		t.Fatalf("only exercised %d compounds", slots)
	}
	t.Logf("%d distinct lemma/compound pairs checked from each token", slots)
}

func TestStoredAliasNeedsMorphologicalEvidence(t *testing.T) {
	verb, noun := "verb", "noun"
	raw := `{"v1":"scull","v2":"sculled","v3":"sculled","gerund":"sculling"}`
	f := DescribeAlias("en_ru", "sculled", "scull", &verb, &raw)
	if f == nil || len(f.Readings) != 2 {
		t.Fatalf("expected both stored slots, got %+v", f)
	}
	if f := DescribeAlias("es_ru", "acequias", "acequia", &noun, nil); f == nil || f.Readings[0].Kind != "plural" {
		t.Fatalf("missing plural: %+v", f)
	}
	for _, tc := range []struct{ course, surface, lemma string }{{"es", "aspidadora", "aspiradora"}, {"en", "happily", "happy"}, {"es", "fui", "ser"}} {
		if f := DescribeAlias(tc.course, tc.surface, tc.lemma, nil, nil); f != nil {
			t.Errorf("%+v gained spurious form %+v", tc, f)
		}
	}
	for _, tc := range []struct {
		s, l string
		want bool
	}{{"read", "despite", false}, {"read", "read", true}, {"accomplished", "prod", false}, {"accomplished", "accomplish", true}, {"rareunknownvariant", "rareunknown", true}} {
		if AllowAlias("en_ru", tc.s, tc.l) != tc.want {
			t.Errorf("alias %s -> %s", tc.s, tc.l)
		}
	}
}

func TestProtectedAuxiliaryClosesBothEndsOfTheCompound(t *testing.T) {
	for _, tc := range []struct {
		course, lemma, text string
		want                []string
	}{
		{"es", "haber", "Ha sido fácil. Ha, sido.", []string{"ha", "ha sido"}},
		{"es", "estar", "Está leyendo y está muy contenta.", []string{"está", "está leyendo"}},
		{"en", "have", "She has gone. They have arrived.", []string{"has", "has gone", "have", "have arrived"}},
		{"es", "ser", "Ha comido y ha sido útil.", []string{"ha sido", "sido"}},
		{"es", "haber", "Ha. Sido. Ha\nsido.", []string{"ha"}},
	} {
		got := ProtectedInText(tc.course, tc.text, ProtectedForms(tc.course, tc.lemma))
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s / %s: got %q want %q", tc.lemma, tc.text, got, tc.want)
		}
	}
}

func TestUncataloguedTrainingVerbProtection(t *testing.T) {
	pos := "verb"
	for _, form := range []string{"pignoró", "hemos pignorado"} {
		if !slices.Contains(ProtectedCardForms("es_ru", &models.WordCard{Word: "pignorar", POS: &pos}), form) {
			t.Fatalf("unprotected %s", form)
		}
	}
	raw := `{"v1":"scull","v2":"sculled","gerund":"sculling"}`
	if !slices.Contains(ProtectedCardForms("en_ru", &models.WordCard{Word: "scull", POS: &pos, VerbFormsJSON: &raw}), "sculled") {
		t.Error("missing stored form")
	}
}
