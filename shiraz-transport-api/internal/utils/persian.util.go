package utils

import "strings"

var persianFolds = strings.NewReplacer(
	"ي", "ی",
	"ك", "ک",
	"ۀ", "ه",
	"ة", "ه",
	"أ", "ا",
	"إ", "ا",
	"آ", "ا",
	"ؤ", "و",
	"\u200c", " ", // zero-width non-joiner
	"ً", "", "ٌ", "", "ٍ", "", // tanwin
	"َ", "", "ُ", "", "ِ", "", // fatha/damma/kasra
	"ّ", "", "ْ", "", // shadda/sukun
)

func FoldPersian(s string) string {
	return strings.Join(strings.Fields(persianFolds.Replace(strings.ToLower(s))), " ")
}
