// Package scanner diagnostique les lecteurs de codes-barres en émulation
// clavier (HID « wedge ») : le lecteur envoie des positions de touches selon
// la disposition pour laquelle il est configuré, Windows les interprète selon
// la disposition du poste. Un lecteur QWERTY sur un poste AZERTY belge
// produit « Q » pour « A », « & » pour « 1 »… Le paquet simule toutes les
// combinaisons pour identifier la configuration réelle.
package scanner

// Key est une position de touche (nommée d'après le clavier US) + modificateurs.
type Key struct {
	Pos   string
	Shift bool
	AltGr bool
}

// Layout associe chaque position à ses caractères : [normal, maj, AltGr].
type Layout struct {
	ID   string
	Name string
	KLID string // identifiant Windows (GetKeyboardLayoutName)
	Keys map[string][3]rune
}

func letters(l map[string][3]rune, pos, chars string) {
	p := []rune(pos)
	c := []rune(chars)
	for i := range p {
		lc := c[i]
		uc := lc - 'a' + 'A'
		l[string(p[i])] = [3]rune{lc, uc, 0}
	}
}

func base() map[string][3]rune { return map[string][3]rune{"Space": {' ', ' ', 0}} }

// Layouts pris en charge.
var Layouts = func() map[string]*Layout {
	us := base()
	letters(us, "QWERTYUIOPASDFGHJKLZXCVBNM", "qwertyuiopasdfghjklzxcvbnm")
	for k, v := range map[string][3]rune{"Grave": {'`', '~'}, "1": {'1', '!'}, "2": {'2', '@'}, "3": {'3', '#'}, "4": {'4', '$'}, "5": {'5', '%'},
		"6": {'6', '^'}, "7": {'7', '&'}, "8": {'8', '*'}, "9": {'9', '('}, "0": {'0', ')'}, "Minus": {'-', '_'}, "Equal": {'=', '+'},
		"LBracket": {'[', '{'}, "RBracket": {']', '}'}, "Backslash": {'\\', '|'}, "Semicolon": {';', ':'}, "Quote": {'\'', '"'},
		"Comma": {',', '<'}, "Period": {'.', '>'}, "Slash": {'/', '?'}} {
		us[k] = v
	}
	uk := base()
	for k, v := range us {
		uk[k] = v
	}
	for k, v := range map[string][3]rune{"2": {'2', '"'}, "3": {'3', '£'}, "Quote": {'\'', '@'}, "Backslash": {'#', '~'}, "Grave": {'`', '¬'},
		"IntlBackslash": {'\\', '|'}} {
		uk[k] = v
	}
	fr := base()
	letters(fr, "QWERTYUIOPASDFGHJKLZXCVBN", "azertyuiopqsdfghjklwxcvbn")
	fr["Semicolon"] = [3]rune{'m', 'M', 0}
	for k, v := range map[string][3]rune{"Grave": {'²', 0}, "1": {'&', '1'}, "2": {'é', '2', '~'}, "3": {'"', '3', '#'}, "4": {'\'', '4', '{'},
		"5": {'(', '5', '['}, "6": {'-', '6', '|'}, "7": {'è', '7', '`'}, "8": {'_', '8', '\\'}, "9": {'ç', '9', '^'}, "0": {'à', '0', '@'},
		"Minus": {')', '°', ']'}, "Equal": {'=', '+', '}'}, "LBracket": {'^', '¨'}, "RBracket": {'$', '£', '¤'}, "Quote": {'ù', '%'},
		"Backslash": {'*', 'µ'}, "IntlBackslash": {'<', '>'}, "M": {',', '?'}, "Comma": {';', '.'}, "Period": {':', '/'}, "Slash": {'!', '§'}} {
		fr[k] = v
	}
	be := base()
	letters(be, "QWERTYUIOPASDFGHJKLZXCVBN", "azertyuiopqsdfghjklwxcvbn")
	be["Semicolon"] = [3]rune{'m', 'M', 0}
	for k, v := range map[string][3]rune{"Grave": {'²', '³'}, "1": {'&', '1', '|'}, "2": {'é', '2', '@'}, "3": {'"', '3', '#'}, "4": {'\'', '4'},
		"5": {'(', '5'}, "6": {'§', '6', '^'}, "7": {'è', '7'}, "8": {'!', '8'}, "9": {'ç', '9', '{'}, "0": {'à', '0', '}'},
		"Minus": {')', '°'}, "Equal": {'-', '_'}, "LBracket": {'^', '¨', '['}, "RBracket": {'$', '*', ']'}, "Quote": {'ù', '%', '´'},
		"Backslash": {'µ', '£', '`'}, "IntlBackslash": {'<', '>', '\\'}, "M": {',', '?'}, "Comma": {';', '.'}, "Period": {':', '/'},
		"Slash": {'=', '+', '~'}} {
		be[k] = v
	}
	de := base()
	letters(de, "QWERTZUIOPASDFGHJKLYXCVBNM", "qwertyuiopasdfghjklzxcvbnm")
	for k, v := range map[string][3]rune{"Grave": {'^', '°'}, "1": {'1', '!'}, "2": {'2', '"', '²'}, "3": {'3', '§', '³'}, "4": {'4', '$'},
		"5": {'5', '%'}, "6": {'6', '&'}, "7": {'7', '/', '{'}, "8": {'8', '(', '['}, "9": {'9', ')', ']'}, "0": {'0', '=', '}'},
		"Minus": {'ß', '?', '\\'}, "Equal": {'´', '`'}, "LBracket": {'ü', 'Ü'}, "RBracket": {'+', '*', '~'}, "Semicolon": {'ö', 'Ö'},
		"Quote": {'ä', 'Ä'}, "Backslash": {'#', '\''}, "IntlBackslash": {'<', '>', '|'}, "Comma": {',', ';'}, "Period": {'.', ':'},
		"Slash": {'-', '_'}} {
		de[k] = v
	}
	// QWERTZ : Y et Z permutés par rapport au positionnement US.
	de["Y"], de["Z"] = [3]rune{'z', 'Z'}, [3]rune{'y', 'Y'}
	return map[string]*Layout{
		"us": {ID: "us", Name: "QWERTY US", KLID: "00000409", Keys: us},
		"uk": {ID: "uk", Name: "QWERTY UK", KLID: "00000809", Keys: uk},
		"fr": {ID: "fr", Name: "AZERTY France", KLID: "0000040C", Keys: fr},
		"be": {ID: "be", Name: "AZERTY Belgique", KLID: "0000080C", Keys: be},
		"de": {ID: "de", Name: "QWERTZ Allemagne", KLID: "00000407", Keys: de},
	}
}()

// LayoutByKLID retrouve une disposition depuis l'identifiant Windows
// (« 0000080C » ; « 00000813 » Belge (point) et « 00000413 » Néerlandais
// sont rattachés aux dispositions physiques correspondantes).
func LayoutByKLID(klid string) *Layout {
	switch klid {
	case "00000813":
		return Layouts["be"]
	case "00000413", "00020409":
		return Layouts["us"]
	case "0000100C", "00000807":
		return Layouts["de"]
	}
	for _, l := range Layouts {
		if l.KLID == klid {
			return l
		}
	}
	return nil
}

// KeyFor renvoie la touche produisant r dans la disposition.
func (l *Layout) KeyFor(r rune) (Key, bool) {
	for pos, v := range l.Keys {
		switch r {
		case v[0]:
			return Key{Pos: pos}, true
		case v[1]:
			return Key{Pos: pos, Shift: true}, true
		}
	}
	for pos, v := range l.Keys {
		if v[2] != 0 && v[2] == r {
			return Key{Pos: pos, AltGr: true}, true
		}
	}
	return Key{}, false
}

// Type renvoie le caractère produit par une touche (0 si aucun).
func (l *Layout) Type(k Key) rune {
	v, ok := l.Keys[k.Pos]
	if !ok {
		return 0
	}
	switch {
	case k.AltGr:
		return v[2]
	case k.Shift:
		return v[1]
	}
	return v[0]
}
