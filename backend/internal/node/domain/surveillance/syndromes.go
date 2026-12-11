package surveillance

import "strings"

// Syndrome is a group of diagnoses watched for outbreaks. It is a public
// health grouping of ICD-10 codes, not a diagnosis.
type Syndrome string

// The watched syndromes. The database checks the same list.
const (
	Respiratory      Syndrome = "respiratory"
	Gastrointestinal Syndrome = "gastrointestinal"
	FeverSepsis      Syndrome = "fever_sepsis"
	Rash             Syndrome = "rash"
	Neurological     Syndrome = "neurological"
)

// Syndromes lists every watched syndrome, in display order.
var Syndromes = []Syndrome{Respiratory, Gastrointestinal, FeverSepsis, Rash, Neurological}

// codeRange is an inclusive range of ICD-10 categories (letter + two digits).
type codeRange struct{ from, to string }

// syndromeCodes maps each syndrome to the ICD-10 categories it counts. The
// ranges follow common syndromic surveillance groupings (acute respiratory
// infection, acute gastroenteritis, sepsis and fever, fever with rash,
// meningitis); chronic conditions such as asthma are left out on purpose.
var syndromeCodes = map[Syndrome][]codeRange{
	Respiratory:      {{"J00", "J22"}, {"U07", "U07"}},
	Gastrointestinal: {{"A00", "A09"}},
	FeverSepsis:      {{"A40", "A41"}, {"R50", "R50"}},
	Rash:             {{"B01", "B01"}, {"B05", "B06"}, {"B09", "B09"}},
	Neurological:     {{"A39", "A39"}, {"A87", "A87"}, {"G00", "G03"}},
}

// Classify returns the syndrome an ICD-10 code counts for, if any.
func Classify(code string) (Syndrome, bool) {
	cat := strings.ToUpper(strings.TrimSpace(code))
	if len(cat) < 3 {
		return "", false
	}
	cat = cat[:3]
	for _, s := range Syndromes {
		for _, r := range syndromeCodes[s] {
			if cat >= r.from && cat <= r.to {
				return s, true
			}
		}
	}
	return "", false
}

// Valid reports whether s is a watched syndrome.
func (s Syndrome) Valid() bool {
	_, ok := syndromeCodes[s]
	return ok
}
