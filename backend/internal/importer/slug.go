package importer

import (
	"strings"
	"unicode"
)

var cityTransliteration = map[rune]string{
	'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ё': "yo",
	'ж': "zh", 'з': "z", 'и': "i", 'й': "y", 'к': "k", 'л': "l", 'м': "m",
	'н': "n", 'о': "o", 'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u",
	'ф': "f", 'х': "kh", 'ц': "ts", 'ч': "ch", 'ш': "sh", 'щ': "shch",
	'ъ': "", 'ы': "y", 'ь': "", 'э': "e", 'ю': "yu", 'я': "ya",
}

func CitySlug(name string) string {
	var slug strings.Builder
	pendingSeparator := false
	for _, char := range strings.ToLower(strings.TrimSpace(name)) {
		if transliteration, ok := cityTransliteration[char]; ok {
			if transliteration == "" {
				continue
			}
			if pendingSeparator && slug.Len() > 0 {
				slug.WriteByte('-')
			}
			slug.WriteString(transliteration)
			pendingSeparator = false
			continue
		}
		if unicode.IsLetter(char) || unicode.IsDigit(char) {
			if pendingSeparator && slug.Len() > 0 {
				slug.WriteByte('-')
			}
			slug.WriteRune(char)
			pendingSeparator = false
			continue
		}
		pendingSeparator = true
	}
	return strings.Trim(slug.String(), "-")
}
